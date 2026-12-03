package dev.airulebook;

import com.google.gson.Gson;
import com.google.gson.JsonArray;
import com.google.gson.JsonElement;
import com.google.gson.JsonNull;
import com.google.gson.JsonObject;
import com.google.gson.JsonPrimitive;
import com.intellij.ide.BrowserUtil;
import com.intellij.notification.NotificationGroupManager;
import com.intellij.notification.NotificationType;
import com.intellij.openapi.application.ApplicationManager;
import com.intellij.openapi.application.ModalityState;
import com.intellij.openapi.fileChooser.FileChooser;
import com.intellij.openapi.fileChooser.FileChooserDescriptor;
import com.intellij.openapi.fileChooser.FileChooserFactory;
import com.intellij.openapi.fileChooser.FileSaverDescriptor;
import com.intellij.openapi.fileEditor.FileEditorManager;
import com.intellij.openapi.ide.CopyPasteManager;
import com.intellij.openapi.project.Project;
import com.intellij.openapi.vfs.LocalFileSystem;
import com.intellij.openapi.vfs.VirtualFile;
import com.intellij.openapi.vfs.VirtualFileWrapper;
import com.intellij.ui.JBColor;
import com.intellij.util.ui.UIUtil;

import java.awt.Color;
import java.awt.datatransfer.StringSelection;
import java.io.IOException;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.DirectoryStream;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.Paths;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Set;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicReference;
import java.util.regex.Pattern;

/**
 * IntelliJ side of the Host interface used by the shared web UI (see src/core/host.ts).
 * Every path coming from the UI is workspace-relative and validated before use.
 */
final class RulebookHost {
    private static final Set<String> SKIP_DIRS = new HashSet<>(Arrays.asList(
            ".git", "node_modules", "target", "build", "dist", "out", ".idea", ".gradle", ".next", ".nuxt",
            "coverage", "vendor", ".venv", "venv", "__pycache__", ".turbo", ".cache", "bin", "obj", ".mvn"));
    private static final Pattern SAFE_VALUE = Pattern.compile("^[\\w./-]+$");

    private final Project project;
    private final Path root;
    private final Gson gson = new Gson();

    RulebookHost(Project project) {
        this.project = project;
        String base = project.getBasePath();
        this.root = base == null ? null : Paths.get(base).toAbsolutePath().normalize();
    }

    JsonElement call(String method, JsonArray p) throws Exception {
        switch (method) {
            case "info": return info();
            case "listFiles": return listFiles(p.get(0).getAsInt(), p.get(1).getAsInt());
            case "readFiles": return readFiles(p.get(0).getAsJsonArray());
            case "writeFiles": writeFiles(p.get(0).getAsJsonArray()); return JsonNull.INSTANCE;
            case "deleteFiles": deleteFiles(p.get(0).getAsJsonArray()); return JsonNull.INSTANCE;
            case "git": return git(p.get(0).getAsJsonArray());
            case "openFile": openFile(p.get(0).getAsString()); return JsonNull.INSTANCE;
            case "openUrl": openUrl(p.get(0).getAsString()); return JsonNull.INSTANCE;
            case "copy": CopyPasteManager.getInstance().setContents(new StringSelection(p.get(0).getAsString())); return JsonNull.INSTANCE;
            case "pickFile": return pickFile(p.get(0).getAsString());
            case "saveFile": return saveFile(p.get(0).getAsString(), p.get(1).getAsString());
            case "notify": notify(p.get(0).getAsString(), p.get(1).getAsString()); return JsonNull.INSTANCE;
            default: throw new IllegalArgumentException("Unknown method " + method);
        }
    }

    static String hex(Color c) {
        return String.format("#%02x%02x%02x", c.getRed(), c.getGreen(), c.getBlue());
    }

    static JsonObject themeInfo() {
        JsonObject colors = new JsonObject();
        colors.addProperty("bg", hex(UIUtil.getPanelBackground()));
        colors.addProperty("fg", hex(UIUtil.getLabelForeground()));
        colors.addProperty("muted", hex(UIUtil.getContextHelpForeground()));
        colors.addProperty("input", hex(UIUtil.getTextFieldBackground()));
        JsonObject o = new JsonObject();
        o.addProperty("theme", JBColor.isBright() ? "light" : "dark");
        o.add("colors", colors);
        return o;
    }

    private JsonObject info() {
        JsonObject o = themeInfo();
        o.addProperty("ide", "intellij");
        o.addProperty("lang", Locale.getDefault().getLanguage());
        if (root != null) o.addProperty("workspace", project.getName());
        else o.add("workspace", JsonNull.INSTANCE);
        o.addProperty("version", "1.0.0");
        return o;
    }

    private Path resolve(String rel) {
        if (root == null) throw new IllegalStateException("No project folder");
        String norm = rel.replace('\\', '/');
        while (norm.startsWith("./")) norm = norm.substring(2);
        if (norm.isEmpty() || norm.startsWith("/") || norm.matches("^[a-zA-Z]:.*") || Arrays.asList(norm.split("/")).contains("..")) {
            throw new IllegalArgumentException("Path outside the workspace: " + rel);
        }
        Path p = root.resolve(norm).normalize();
        if (!p.startsWith(root)) throw new IllegalArgumentException("Path outside the workspace: " + rel);
        return p;
    }

    private JsonArray listFiles(int maxDepth, int maxEntries) throws IOException {
        JsonArray out = new JsonArray();
        if (root != null) walk(root, "", 0, maxDepth, maxEntries, out);
        return out;
    }

    private void walk(Path dir, String rel, int depth, int maxDepth, int max, JsonArray out) throws IOException {
        if (out.size() >= max) return;
        try (DirectoryStream<Path> ds = Files.newDirectoryStream(dir)) {
            for (Path e : ds) {
                if (out.size() >= max) return;
                String name = e.getFileName().toString();
                String r = rel.isEmpty() ? name : rel + "/" + name;
                if (Files.isSymbolicLink(e)) continue;
                if (Files.isDirectory(e)) {
                    if (!SKIP_DIRS.contains(name) && depth < maxDepth) walk(e, r, depth + 1, maxDepth, max, out);
                } else if (Files.isRegularFile(e)) {
                    out.add(r);
                }
            }
        } catch (IOException | SecurityException ignored) {
            // unreadable folder: skip
        }
    }

    private JsonObject readFiles(JsonArray paths) {
        JsonObject o = new JsonObject();
        for (JsonElement el : paths) {
            String rel = el.getAsString();
            try {
                Path p = resolve(rel);
                if (Files.isRegularFile(p) && Files.size(p) < 2_000_000) {
                    o.addProperty(rel, new String(Files.readAllBytes(p), StandardCharsets.UTF_8));
                } else {
                    o.add(rel, JsonNull.INSTANCE);
                }
            } catch (Exception e) {
                o.add(rel, JsonNull.INSTANCE);
            }
        }
        return o;
    }

    private void writeFiles(JsonArray files) throws IOException {
        List<Path> touched = new ArrayList<>();
        for (JsonElement el : files) {
            JsonObject f = el.getAsJsonObject();
            Path p = resolve(f.get("path").getAsString());
            Files.createDirectories(p.getParent());
            Files.write(p, f.get("content").getAsString().getBytes(StandardCharsets.UTF_8));
            if (f.has("executable") && !f.get("executable").isJsonNull() && f.get("executable").getAsBoolean()) {
                //noinspection ResultOfMethodCallIgnored
                p.toFile().setExecutable(true, false);
            }
            touched.add(p);
        }
        LocalFileSystem.getInstance().refreshNioFiles(touched);
    }

    private void deleteFiles(JsonArray paths) throws IOException {
        List<Path> touched = new ArrayList<>();
        for (JsonElement el : paths) {
            Path p = resolve(el.getAsString());
            Files.deleteIfExists(p);
            touched.add(p);
            // Remove now-empty folders we created (e.g. .claude/skills/rulebook-java).
            Path dir = p.getParent();
            while (dir != null && dir.startsWith(root) && !dir.equals(root)) {
                try (DirectoryStream<Path> ds = Files.newDirectoryStream(dir)) {
                    if (ds.iterator().hasNext()) break;
                }
                Files.delete(dir);
                touched.add(dir);
                dir = dir.getParent();
            }
        }
        LocalFileSystem.getInstance().refreshNioFiles(touched);
    }

    /** Mirrors allowedGit() in src/core/host.ts. */
    static boolean allowedGit(List<String> args) {
        if (args.isEmpty()) return false;
        if (args.get(0).equals("rev-parse")) {
            for (String a : args) if (!a.matches("^(rev-parse|--is-inside-work-tree|--show-toplevel|--git-dir)$")) return false;
            return true;
        }
        if (args.get(0).equals("config")) {
            List<String> rest = new ArrayList<>();
            for (String a : args.subList(1, args.size())) {
                if (!a.equals("--get") && !a.equals("--local") && !a.equals("--unset")) rest.add(a);
            }
            return !rest.isEmpty() && rest.get(0).equals("core.hooksPath") && rest.size() <= 2
                    && (rest.size() == 1 || SAFE_VALUE.matcher(rest.get(1)).matches());
        }
        return false;
    }

    private JsonObject git(JsonArray a) throws Exception {
        List<String> args = new ArrayList<>();
        for (JsonElement e : a) args.add(e.getAsString());
        JsonObject o = new JsonObject();
        if (root == null || !allowedGit(args)) {
            o.addProperty("code", 1);
            o.addProperty("stdout", "");
            o.addProperty("stderr", "git command not allowed");
            return o;
        }
        List<String> cmd = new ArrayList<>();
        cmd.add("git");
        cmd.addAll(args);
        ProcessBuilder pb = new ProcessBuilder(cmd).directory(root.toFile());
        Process proc;
        try {
            proc = pb.start();
        } catch (IOException e) {
            o.addProperty("code", 127);
            o.addProperty("stdout", "");
            o.addProperty("stderr", "git not found: " + e.getMessage());
            return o;
        }
        String out = readAll(proc.getInputStream());
        String err = readAll(proc.getErrorStream());
        if (!proc.waitFor(10, TimeUnit.SECONDS)) proc.destroyForcibly();
        o.addProperty("code", proc.exitValue());
        o.addProperty("stdout", out);
        o.addProperty("stderr", err);
        return o;
    }

    private static String readAll(InputStream in) throws IOException {
        return new String(in.readAllBytes(), StandardCharsets.UTF_8);
    }

    private void openFile(String rel) {
        Path p = resolve(rel);
        ApplicationManager.getApplication().invokeLater(() -> {
            VirtualFile vf = LocalFileSystem.getInstance().refreshAndFindFileByNioFile(p);
            if (vf != null) FileEditorManager.getInstance(project).openFile(vf, true);
        });
    }

    private void openUrl(String url) {
        if (url.startsWith("https://")) BrowserUtil.browse(url);
    }

    private JsonElement pickFile(String title) throws IOException {
        AtomicReference<VirtualFile> chosen = new AtomicReference<>();
        ApplicationManager.getApplication().invokeAndWait(() -> {
            FileChooserDescriptor d = new FileChooserDescriptor(true, false, false, false, false, false);
            d.setTitle(title);
            chosen.set(FileChooser.chooseFile(d, project, null));
        }, ModalityState.defaultModalityState());
        VirtualFile vf = chosen.get();
        if (vf == null) return JsonNull.INSTANCE;
        JsonObject o = new JsonObject();
        o.addProperty("name", vf.getName());
        o.addProperty("content", new String(vf.contentsToByteArray(), StandardCharsets.UTF_8));
        return o;
    }

    private JsonElement saveFile(String name, String content) throws IOException {
        AtomicReference<VirtualFileWrapper> chosen = new AtomicReference<>();
        ApplicationManager.getApplication().invokeAndWait(() -> {
            FileSaverDescriptor d = new FileSaverDescriptor("AI Rulebook", "");
            chosen.set(FileChooserFactory.getInstance().createSaveFileDialog(d, project).save(root, name));
        }, ModalityState.defaultModalityState());
        VirtualFileWrapper w = chosen.get();
        if (w == null) return JsonNull.INSTANCE;
        Path p = w.getFile().toPath();
        Files.write(p, content.getBytes(StandardCharsets.UTF_8));
        LocalFileSystem.getInstance().refreshNioFiles(List.of(p));
        return new JsonPrimitive(p.toString());
    }

    private void notify(String message, String kind) {
        NotificationType t = "error".equals(kind) ? NotificationType.ERROR : "warn".equals(kind) ? NotificationType.WARNING : NotificationType.INFORMATION;
        NotificationGroupManager.getInstance().getNotificationGroup("AI Rulebook").createNotification(message, t).notify(project);
    }

    String toJson(Object o) {
        return gson.toJson(o);
    }
}
