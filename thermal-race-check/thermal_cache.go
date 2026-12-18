package main

import (
	"os"
	"strconv"
	"strings"
	"sync"
)

type thermalSensorPaths struct {
	cpu     []string
	gpu     []string
	battery []string
}

type thermalSensorCache struct {
	mu          sync.Mutex
	paths       thermalSensorPaths
	initialized bool
}

func discoverThermalSensorPaths(root string) (thermalSensorPaths, bool) {
	var paths thermalSensorPaths

	zones, err := os.ReadDir(root)
	if err != nil {
		return paths, false
	}

	for _, zone := range zones {
		if !strings.HasPrefix(zone.Name(), "thermal_zone") {
			continue
		}
		if !zone.IsDir() && zone.Type()&os.ModeSymlink == 0 {
			continue
		}

		dir := root + "/" + zone.Name()
		kind, err := os.ReadFile(dir + "/type")
		if err != nil {
			continue
		}

		name := strings.TrimSpace(string(kind))
		switch {
		case strings.HasPrefix(name, "cpu-") && strings.HasSuffix(name, "-usr"):
			paths.cpu = append(paths.cpu, dir+"/temp")
		case strings.HasPrefix(name, "gpuss-") && strings.HasSuffix(name, "-usr"):
			paths.gpu = append(paths.gpu, dir+"/temp")
		case name == "battery":
			paths.battery = append(paths.battery, dir+"/temp")
		}
	}

	return paths, len(paths.cpu) > 0 && len(paths.gpu) > 0 && len(paths.battery) > 0
}

func readThermalValue(path string) (float64, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}

	value, err := strconv.ParseFloat(strings.TrimSpace(string(data)), 64)
	if err != nil {
		return 0, false
	}

	if value > 1000 || value < -1000 {
		value /= 1000
	}

	if value < -20 || value > 150 {
		return 0, false
	}

	return value, true
}

func readThermalMaximum(paths []string) (float64, bool, bool) {
	maximum := 0.0
	found := false
	incomplete := false

	for _, path := range paths {
		value, ok := readThermalValue(path)
		if !ok {
			incomplete = true
			continue
		}
		if !found || value > maximum {
			maximum = value
		}
		found = true
	}

	return maximum, found, incomplete
}

func (cache *thermalSensorCache) read(root string) (float64, float64, float64, bool) {
	cache.mu.Lock()
	defer cache.mu.Unlock()

	if !cache.initialized {
		paths, ok := discoverThermalSensorPaths(root)
		if !ok {
			return 0, 0, 0, false
		}
		cache.paths = paths
		cache.initialized = true
	}

	cpu, cpuOK, cpuIncomplete := readThermalMaximum(cache.paths.cpu)
	gpu, gpuOK, gpuIncomplete := readThermalMaximum(cache.paths.gpu)
	battery, batteryOK, batteryIncomplete := readThermalMaximum(cache.paths.battery)

	if !cpuOK || !gpuOK || !batteryOK {
		cache.paths = thermalSensorPaths{}
		cache.initialized = false
		return 0, 0, 0, false
	}

	if cpuIncomplete || gpuIncomplete || batteryIncomplete {
		cache.paths = thermalSensorPaths{}
		cache.initialized = false
	}

	return cpu, gpu, battery, true
}
