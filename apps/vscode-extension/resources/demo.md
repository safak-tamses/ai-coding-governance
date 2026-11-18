### Watch a policy block a bad edit

AIGW ships with a **field-injection** policy. Run the demo and the extension
sends this patch through the gateway:

```java
public class Demo {
  @Autowired          // ← field injection
  private Repo r;
}
```

A real Java AST validator evaluates it and the gateway returns:

> **DECISION: DENY** `[rule=no-field-injection sev=CRITICAL]`
> _Use constructor injection._

The decision streams into your dashboard and is appended to the audit log.
Change the policy under `.aigw/policies/` and the behavior changes with it.
