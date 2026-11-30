package core

import "fmt"

type RuntimeLimits struct {
	MaxActiveRuns           int   `json:"max_active_runs,omitempty"`
	MaxQueuedRuns           int   `json:"max_queued_runs,omitempty"`
	MaxReadyFiles           int   `json:"max_ready_files,omitempty"`
	MaxSchedules            int   `json:"max_schedules,omitempty"`
	MaxCheckJobs            int   `json:"max_check_jobs,omitempty"`
	MaxActiveChecks         int   `json:"max_active_checks,omitempty"`
	MinIntervalSeconds      int64 `json:"min_interval_seconds,omitempty"`
	MaxEnvironmentMemoryMiB int64 `json:"max_environment_memory_mib,omitempty"`
	MaxEnvironmentCPUMillis int64 `json:"max_environment_cpu_millis,omitempty"`
	MaxEnvironmentPIDs      int64 `json:"max_environment_pids,omitempty"`
	MaxEnvironmentSeconds   int   `json:"max_environment_seconds,omitempty"`
}
type TenantLimits = RuntimeLimits

func DefaultRuntimeLimits() RuntimeLimits {
	return RuntimeLimits{MaxActiveRuns: 20, MaxQueuedRuns: 1000, MaxReadyFiles: 1024, MaxSchedules: 100, MaxCheckJobs: 100, MaxActiveChecks: 2, MinIntervalSeconds: 1, MaxEnvironmentMemoryMiB: 4096, MaxEnvironmentCPUMillis: 8000, MaxEnvironmentPIDs: 512, MaxEnvironmentSeconds: 86400}
}
func (l RuntimeLimits) WithDefaults() RuntimeLimits {
	d := DefaultRuntimeLimits()
	if l.MaxActiveRuns == 0 {
		l.MaxActiveRuns = d.MaxActiveRuns
	}
	if l.MaxQueuedRuns == 0 {
		l.MaxQueuedRuns = d.MaxQueuedRuns
	}
	if l.MaxReadyFiles == 0 {
		l.MaxReadyFiles = d.MaxReadyFiles
	}
	if l.MaxSchedules == 0 {
		l.MaxSchedules = d.MaxSchedules
	}
	if l.MaxCheckJobs == 0 {
		l.MaxCheckJobs = d.MaxCheckJobs
	}
	if l.MaxActiveChecks == 0 {
		l.MaxActiveChecks = d.MaxActiveChecks
	}
	if l.MinIntervalSeconds == 0 {
		l.MinIntervalSeconds = d.MinIntervalSeconds
	}
	if l.MaxEnvironmentMemoryMiB == 0 {
		l.MaxEnvironmentMemoryMiB = d.MaxEnvironmentMemoryMiB
	}
	if l.MaxEnvironmentCPUMillis == 0 {
		l.MaxEnvironmentCPUMillis = d.MaxEnvironmentCPUMillis
	}
	if l.MaxEnvironmentPIDs == 0 {
		l.MaxEnvironmentPIDs = d.MaxEnvironmentPIDs
	}
	if l.MaxEnvironmentSeconds == 0 {
		l.MaxEnvironmentSeconds = d.MaxEnvironmentSeconds
	}
	return l
}
func (l RuntimeLimits) Effective(parent RuntimeLimits) (RuntimeLimits, error) {
	out := parent
	ints := []struct {
		value int
		dest  *int
		max   int
	}{{l.MaxActiveRuns, &out.MaxActiveRuns, parent.MaxActiveRuns}, {l.MaxQueuedRuns, &out.MaxQueuedRuns, parent.MaxQueuedRuns}, {l.MaxReadyFiles, &out.MaxReadyFiles, parent.MaxReadyFiles}, {l.MaxSchedules, &out.MaxSchedules, parent.MaxSchedules}, {l.MaxCheckJobs, &out.MaxCheckJobs, parent.MaxCheckJobs}, {l.MaxActiveChecks, &out.MaxActiveChecks, parent.MaxActiveChecks}, {l.MaxEnvironmentSeconds, &out.MaxEnvironmentSeconds, parent.MaxEnvironmentSeconds}}
	for _, f := range ints {
		if f.value < 0 || f.value > f.max {
			return out, fmt.Errorf("tenant limit exceeds platform ceiling")
		}
		if f.value > 0 {
			*f.dest = f.value
		}
	}
	for _, f := range []struct {
		value int64
		dest  *int64
		max   int64
	}{{l.MaxEnvironmentMemoryMiB, &out.MaxEnvironmentMemoryMiB, parent.MaxEnvironmentMemoryMiB}, {l.MaxEnvironmentCPUMillis, &out.MaxEnvironmentCPUMillis, parent.MaxEnvironmentCPUMillis}, {l.MaxEnvironmentPIDs, &out.MaxEnvironmentPIDs, parent.MaxEnvironmentPIDs}} {
		if f.value < 0 || f.value > f.max {
			return out, fmt.Errorf("tenant environment limit exceeds platform ceiling")
		}
		if f.value > 0 {
			*f.dest = f.value
		}
	}
	if l.MinIntervalSeconds < 0 || l.MinIntervalSeconds > 31536000 || l.MinIntervalSeconds > 0 && l.MinIntervalSeconds < parent.MinIntervalSeconds {
		return out, fmt.Errorf("tenant minimum interval is below platform floor")
	}
	if l.MinIntervalSeconds > 0 {
		out.MinIntervalSeconds = l.MinIntervalSeconds
	}
	return out, nil
}
func Capacity(code string) *Error {
	return &Error{Code: code, Message: "runtime capacity reached; retry later", HTTPStatus: 429, Retryable: true, Stage: "admission"}
}

func (l RuntimeLimits) Validate() error {
	if l.MaxActiveRuns < 1 || l.MaxActiveRuns > 1000 || l.MaxQueuedRuns < 1 || l.MaxQueuedRuns > 100000 || l.MaxReadyFiles < 1 || l.MaxReadyFiles > 100000 || l.MaxSchedules < 1 || l.MaxSchedules > 10000 || l.MaxCheckJobs < 1 || l.MaxCheckJobs > 10000 || l.MaxActiveChecks < 1 || l.MaxActiveChecks > 100 || l.MinIntervalSeconds < 1 || l.MinIntervalSeconds > 31536000 || l.MaxEnvironmentMemoryMiB < 32 || l.MaxEnvironmentMemoryMiB > 65536 || l.MaxEnvironmentCPUMillis < 100 || l.MaxEnvironmentCPUMillis > 64000 || l.MaxEnvironmentPIDs < 8 || l.MaxEnvironmentPIDs > 4096 || l.MaxEnvironmentSeconds < 1 || l.MaxEnvironmentSeconds > 86400 {
		return fmt.Errorf("invalid platform runtime limits")
	}
	return nil
}
func (l RuntimeLimits) AllowsEnvironment(x *ExecutionConfig) bool {
	return x == nil || x.MemoryMiB <= l.MaxEnvironmentMemoryMiB && x.CPUMillis <= l.MaxEnvironmentCPUMillis && x.PIDs <= l.MaxEnvironmentPIDs && x.TimeoutSeconds <= l.MaxEnvironmentSeconds
}
