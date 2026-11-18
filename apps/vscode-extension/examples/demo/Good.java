// This file is ALLOWED: it uses constructor injection, so the
// no-field-injection policy does not fire.
public class Good {
  private final Repo r;

  Good(Repo r) {
    this.r = r;
  }
}
