# MDM / Endpoint policy (E4)

E4 enforcement (master plan §5.4, §15.4) requires that the local gateway cannot
be trivially removed by the user. This is delivered via MDM/endpoint tooling,
not by the daemon alone:

- Deploy and pin the signed `gateway-agent` binary and `aigw` CLI.
- Enforce the agent's managed configuration (deny native Write/Edit/Bash).
- Apply host firewall egress allowlist (LLM endpoints, registries, Git).
- Prevent service termination / tampering; monitor compliance.
- Pair with CI/CD policy gates (§14.5) as the final boundary.

Example profiles (Jamf/Intune) are added per customer engagement.
