# Registers gateway-agent as a Windows service (Phase 12).
# Requires NSSM or sc.exe; real installer signs the binary (§16 binary signing).
param([string]$Workspace = "$env:USERPROFILE\work")
sc.exe create AIGWGateway binPath= "`"C:\Program Files\AIGW\gateway-agent.exe`" serve --workspace `"$Workspace`"" start= auto
Write-Host "AIGW gateway service registered."
