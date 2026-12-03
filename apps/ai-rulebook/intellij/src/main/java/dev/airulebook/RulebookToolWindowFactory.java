package dev.airulebook;

import com.google.gson.JsonArray;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import com.google.gson.JsonParser;
import com.intellij.ide.ui.LafManagerListener;
import com.intellij.openapi.application.ApplicationManager;
import com.intellij.openapi.project.DumbAware;
import com.intellij.openapi.project.Project;
import com.intellij.openapi.util.Disposer;
import com.intellij.openapi.wm.ToolWindow;
import com.intellij.openapi.wm.ToolWindowFactory;
import com.intellij.ui.components.JBLabel;
import com.intellij.ui.content.Content;
import com.intellij.ui.content.ContentFactory;
import com.intellij.ui.jcef.JBCefApp;
import com.intellij.ui.jcef.JBCefBrowser;
import com.intellij.ui.jcef.JBCefBrowserBase;
import com.intellij.ui.jcef.JBCefJSQuery;
import org.cef.browser.CefBrowser;
import org.cef.browser.CefFrame;
import org.cef.handler.CefLoadHandlerAdapter;
import org.jetbrains.annotations.NotNull;

import javax.swing.SwingConstants;
import java.io.IOException;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;

/** Hosts the shared AI Rulebook web UI in a JCEF browser inside a tool window. */
public final class RulebookToolWindowFactory implements ToolWindowFactory, DumbAware {

    @Override
    public void createToolWindowContent(@NotNull Project project, @NotNull ToolWindow toolWindow) {
        ContentFactory cf = ContentFactory.getInstance();
        if (!JBCefApp.isSupported()) {
            JBLabel label = new JBLabel("<html><center>AI Rulebook needs the embedded browser (JCEF).<br>"
                    + "Enable it via Help → Find Action → Choose Boot Java Runtime (a JBR with JCEF).</center></html>",
                    SwingConstants.CENTER);
            toolWindow.getContentManager().addContent(cf.createContent(label, "", false));
            return;
        }

        String html;
        try (InputStream in = RulebookToolWindowFactory.class.getResourceAsStream("/webui/index.html")) {
            if (in == null) throw new IOException("webui/index.html missing from the plugin");
            html = new String(in.readAllBytes(), StandardCharsets.UTF_8);
        } catch (IOException e) {
            toolWindow.getContentManager().addContent(cf.createContent(new JBLabel(e.getMessage()), "", false));
            return;
        }

        JBCefBrowser browser = new JBCefBrowser();
        JBCefJSQuery query = JBCefJSQuery.create((JBCefBrowserBase) browser);
        RulebookHost host = new RulebookHost(project);

        query.addHandler(request -> {
            ApplicationManager.getApplication().executeOnPooledThread(() -> respond(browser, host, request));
            return null;
        });

        browser.getJBCefClient().addLoadHandler(new CefLoadHandlerAdapter() {
            @Override
            public void onLoadEnd(CefBrowser cef, CefFrame frame, int httpStatusCode) {
                if (!frame.isMain()) return;
                String js = "window.__rbPost = function(msg) {" + query.inject("msg") + "};";
                cef.executeJavaScript(js, cef.getURL(), 0);
            }
        }, browser.getCefBrowser());

        browser.loadHTML(html);

        Content content = cf.createContent(browser.getComponent(), "", false);
        content.setDisposer(browser);
        toolWindow.getContentManager().addContent(content);
        Disposer.register(browser, query);

        // Follow IDE theme changes.
        ApplicationManager.getApplication().getMessageBus().connect(browser)
                .subscribe(LafManagerListener.TOPIC, (LafManagerListener) source -> {
                    JsonObject ev = new JsonObject();
                    ev.addProperty("event", "theme");
                    ev.add("data", RulebookHost.themeInfo());
                    push(browser, ev.toString());
                });
    }

    private static void respond(JBCefBrowser browser, RulebookHost host, String request) {
        JsonObject res = new JsonObject();
        try {
            JsonObject msg = JsonParser.parseString(request).getAsJsonObject();
            res.add("id", msg.get("id"));
            JsonArray params = msg.has("params") && msg.get("params").isJsonArray() ? msg.getAsJsonArray("params") : new JsonArray();
            JsonElement result = host.call(msg.get("method").getAsString(), params);
            res.add("result", result);
        } catch (Throwable t) {
            res.addProperty("error", t.getMessage() == null ? t.toString() : t.getMessage());
        }
        push(browser, host.toJson(res));
    }

    private static void push(JBCefBrowser browser, String json) {
        CefBrowser cef = browser.getCefBrowser();
        cef.executeJavaScript("window.__rbReceive && window.__rbReceive(" + json + ");", cef.getURL(), 0);
    }
}
