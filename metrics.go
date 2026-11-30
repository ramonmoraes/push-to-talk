package main

/*
#include <mach/mach.h>

static unsigned long long ptt_activity_monitor_memory(unsigned long long *resident) {
	task_vm_info_data_t info;
	mach_msg_type_number_t count = TASK_VM_INFO_COUNT;
	if (task_info(mach_task_self(), TASK_VM_INFO, (task_info_t)&info, &count) != KERN_SUCCESS) {
		*resident = 0;
		return 0;
	}
	*resident = info.resident_size;
	return info.phys_footprint;
}
*/
import "C"

import (
	"syscall"
	"time"
)

const bytesPerMB = 1024 * 1024

func processMemory() (activityMonitorFootprint, resident uint64) {
	var residentBytes C.ulonglong
	footprintBytes := C.ptt_activity_monitor_memory(&residentBytes)
	return uint64(footprintBytes), uint64(residentBytes)
}

func memoryFootprint() uint64 {
	footprint, _ := processMemory()
	return footprint
}

func processCPUTimeAcrossAllThreads() time.Duration {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		return 0
	}
	return time.Duration(usage.Utime.Nano() + usage.Stime.Nano())
}
