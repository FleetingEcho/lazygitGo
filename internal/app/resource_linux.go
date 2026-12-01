package app

import (
	"bytes"
	"os"
	"strconv"
	"strings"
)

// clockTicks is how many ticks of CPU time a second holds in /proc/<pid>/stat.
// Linux fixes it at 100 for every architecture it runs on.
const clockTicks = 100

func systemMemoryBytes() uint64 {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		if rest, ok := strings.CutPrefix(line, "MemTotal:"); ok {
			fields := strings.Fields(rest)
			if len(fields) > 0 {
				kb, _ := strconv.ParseUint(fields[0], 10, 64)
				return kb * 1024
			}
		}
	}
	return 0
}

type procStat struct {
	ppid         int
	cpuTicks     uint64 // user + system, this process
	childTicks   uint64 // user + system of children it has waited for
	residentPage uint64
}

// parseProcStat reads one /proc/<pid>/stat. The command name sits in
// parentheses and may hold spaces or parentheses, so the rest is read from the
// last closing one.
func parseProcStat(data []byte) (procStat, bool) {
	end := bytes.LastIndexByte(data, ')')
	if end < 0 || end+2 > len(data) {
		return procStat{}, false
	}
	fields := strings.Fields(string(data[end+2:]))
	// After pid and comm: state is field 0, ppid 1, utime 11, stime 12,
	// cutime 13, cstime 14, rss 21.
	if len(fields) < 22 {
		return procStat{}, false
	}
	number := func(i int) uint64 {
		v, _ := strconv.ParseUint(fields[i], 10, 64)
		return v
	}
	ppid, _ := strconv.Atoi(fields[1])
	return procStat{
		ppid: ppid, cpuTicks: number(11) + number(12),
		childTicks: number(13) + number(14), residentPage: number(21),
	}, true
}

// readProcessTree is the CPU time and resident memory of this process and every
// process below it: the git commands the app starts are the heavy part.
func readProcessTree() (cpuSeconds float64, rss uint64, ok bool) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0, 0, false
	}
	self := os.Getpid()
	procs := make(map[int]procStat, 256)
	children := make(map[int][]int)
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		data, err := os.ReadFile("/proc/" + entry.Name() + "/stat")
		if err != nil {
			continue
		}
		if stat, ok := parseProcStat(data); ok {
			procs[pid] = stat
			children[stat.ppid] = append(children[stat.ppid], pid)
		}
	}
	root, found := procs[self]
	if !found {
		return 0, 0, false
	}
	ticks := root.childTicks // children already gone still count
	queue := []int{self}
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		ticks += procs[pid].cpuTicks
		rss += privateMemory(pid)
		queue = append(queue, children[pid]...)
	}
	return float64(ticks) / clockTicks, rss, true
}

// privateMemory is the memory a process holds for itself: its anonymous pages
// (the heap, the stacks) and shared memory it created. The resident size counts
// the program and every shared library mapped in as well, which belong to the
// system and are shared with other programs, so it overstates what the app uses.
func privateMemory(pid int) uint64 {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return 0
	}
	var total uint64
	for _, line := range strings.Split(string(data), "\n") {
		for _, key := range []string{"RssAnon:", "RssShmem:"} {
			if rest, ok := strings.CutPrefix(line, key); ok {
				fields := strings.Fields(rest)
				if len(fields) > 0 {
					kb, _ := strconv.ParseUint(fields[0], 10, 64)
					total += kb * 1024
				}
			}
		}
	}
	return total
}

func privateMemoryOfSelf() uint64 { return privateMemory(os.Getpid()) }
