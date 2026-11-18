# AIGW examples

Ready-to-copy files for trying the extension.

| File | Purpose |
|------|---------|
| `policies/no-field-injection.json` | The demo policy: DENY Java `@Autowired` field injection. Copy into your workspace `.aigw/policies/`. |
| `demo/Bad.java` | A change the policy **blocks** (field injection). |
| `demo/Good.java` | A change the policy **allows** (constructor injection). |

## Try it

1. Copy `policies/no-field-injection.json` into `<your-workspace>/.aigw/policies/`
   (the extension also seeds this for you on first run).
2. Run **`AIGW: Start Gateway`**, then **`AIGW: Run Policy Demo`**.
3. Watch the **DENY** appear in the dashboard, then open `demo/Good.java` to see
   what a compliant version looks like.

## Write your own policy

A policy is a small JSON document:

```jsonc
{
  "apiVersion": "aigateway.io/v1",
  "kind": "Policy",
  "metadata": { "id": "my-rule", "version": "1.0.0", "owner": "me" },
  "spec": {
    "scope": { "languages": ["java"] },        // which files it applies to
    "rules": [{
      "id": "my-rule",
      "trigger": "before_tool_execution",       // check before the agent acts
      "operation": "workspace.apply_patch",     // the tool call to gate
      "severity": "CRITICAL",
      "validator": { "type": "ast", "engine": "java" },
      "action": { "decision": "DENY", "feedback": "Explain the fix here." }
    }]
  }
}
```

Drop it in `.aigw/policies/` and restart the gateway — the new rule is live.
