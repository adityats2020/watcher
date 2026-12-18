# Keeps Windows from idle sleep / Modern Standby while a benchmark with real-time waits runs.
# Used by run_evocode.sh for the Target 2 break arms; the runner kills this process when it exits.
# ES_CONTINUOUS (0x80000000) | ES_SYSTEM_REQUIRED (0x00000001). Lid close or the power button still sleep the PC.
$sig = '[DllImport("kernel32.dll")] public static extern uint SetThreadExecutionState(uint flags);'
$k = Add-Type -Name KeepAwake -Namespace Watcher -PassThru -MemberDefinition $sig
while ($true) {
    [void]$k::SetThreadExecutionState([uint32]2147483649)
    Start-Sleep -Seconds 30
}
