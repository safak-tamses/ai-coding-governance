// This file is BLOCKED by the no-field-injection policy.
// AIGW returns DENY with feedback: "Use constructor injection."
public class Bad {
  @Autowired
  private Repo r;
}
