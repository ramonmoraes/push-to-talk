package main

/*
#include <mach/mach.h>

// phys_footprint is what Activity Monitor shows as "Memory" for a process.
static unsigned long long ptt_footprint(unsigned long long *resident) {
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
	"sync"
	"syscall"
	"time"
)

const mb = 1024 * 1024

// memory returns the process memory footprint and resident size in bytes.
func memory() (footprint, resident uint64) {
	var r C.ulonglong
	f := C.ptt_footprint(&r)
	return uint64(f), uint64(r)
}

func footprint() uint64 { f, _ := memory(); return f }

// cpuTime is the total user+system CPU time used by this process so far,
// summed over all threads (so it grows faster than wall time on multiple cores).
func cpuTime() time.Duration {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return 0
	}
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}

// peakSampler polls the memory footprint until stopped and reports the highest value seen.
type peakSampler struct {
	stop chan struct{}
	wg   sync.WaitGroup
	peak uint64
}

func startPeakSampler() *peakSampler {
	s := &peakSampler{stop: make(chan struct{}), peak: footprint()}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		t := time.NewTicker(10 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-s.stop:
				return
			case <-t.C:
				if f := footprint(); f > s.peak {
					s.peak = f
				}
			}
		}
	}()
	return s
}

func (s *peakSampler) Stop() uint64 {
	close(s.stop)
	s.wg.Wait()
	if f := footprint(); f > s.peak {
		s.peak = f
	}
	return s.peak
}
