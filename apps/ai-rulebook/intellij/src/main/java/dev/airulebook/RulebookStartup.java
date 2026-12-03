package dev.airulebook;

import com.intellij.notification.NotificationAction;
import com.intellij.notification.NotificationGroupManager;
import com.intellij.notification.NotificationType;
import com.intellij.openapi.project.Project;
import com.intellij.openapi.startup.StartupActivity;
import com.intellij.openapi.wm.ToolWindow;
import com.intellij.openapi.wm.ToolWindowManager;
import org.jetbrains.annotations.NotNull;

import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.Paths;

/**
 * When the project has .rulebook/rules.json that is newer than the last sync (e.g. after git pull),
 * offer to open the panel; the panel syncs the instruction files automatically when it opens.
 */
public final class RulebookStartup implements StartupActivity.DumbAware {
    @Override
    public void runActivity(@NotNull Project project) {
        String base = project.getBasePath();
        if (base == null) return;
        Path rules = Paths.get(base, ".rulebook", "rules.json");
        Path state = Paths.get(base, ".rulebook", "state.json");
        try {
            if (!Files.isRegularFile(rules)) return;
            boolean stale = !Files.isRegularFile(state)
                    || Files.getLastModifiedTime(rules).compareTo(Files.getLastModifiedTime(state)) > 0;
            if (!stale) return;
        } catch (Exception e) {
            return;
        }
        NotificationGroupManager.getInstance().getNotificationGroup("AI Rulebook")
                .createNotification("AI Rulebook", "The team's coding rules changed. Open the panel to update the Copilot and Claude instruction files.", NotificationType.INFORMATION)
                .addAction(NotificationAction.createSimpleExpiring("Update now", () -> {
                    ToolWindow tw = ToolWindowManager.getInstance(project).getToolWindow("AI Rulebook");
                    if (tw != null) tw.activate(null);
                }))
                .notify(project);
    }
}
