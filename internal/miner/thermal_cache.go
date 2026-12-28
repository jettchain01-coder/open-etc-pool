package miner

import (
	"os"
	"strconv"
	"strings"
	"sync"
)

type thermalSensor struct {
	typePath string
	tempPath string
	kind     string
}

type thermalSensorPaths struct {
	cpu     []thermalSensor
	gpu     []thermalSensor
	battery []thermalSensor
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
		typePath := dir + "/type"
		tempPath := dir + "/temp"

		data, err := os.ReadFile(typePath)
		if err != nil {
			continue
		}

		name := strings.TrimSpace(string(data))
		sensor := thermalSensor{
			typePath: typePath,
			tempPath: tempPath,
			kind:     name,
		}

		switch {
		case strings.HasPrefix(name, "cpu-") && strings.HasSuffix(name, "-usr"):
			paths.cpu = append(paths.cpu, sensor)
		case strings.HasPrefix(name, "gpuss-") && strings.HasSuffix(name, "-usr"):
			paths.gpu = append(paths.gpu, sensor)
		case name == "battery":
			paths.battery = append(paths.battery, sensor)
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

// The type is checked immediately before its temperature is read.
// changed means the cached sensor identity is no longer trustworthy.
func readThermalMaximum(sensors []thermalSensor) (float64, bool, bool, bool) {
	maximum := 0.0
	found := false
	incomplete := false

	for _, sensor := range sensors {
		data, err := os.ReadFile(sensor.typePath)
		if err != nil || strings.TrimSpace(string(data)) != sensor.kind {
			return 0, false, false, true
		}

		value, ok := readThermalValue(sensor.tempPath)
		if !ok {
			incomplete = true
			continue
		}

		if !found || value > maximum {
			maximum = value
		}
		found = true
	}

	return maximum, found, incomplete, false
}

func (cache *thermalSensorCache) invalidate() {
	cache.paths = thermalSensorPaths{}
	cache.initialized = false
}

func (cache *thermalSensorCache) discover(root string) bool {
	paths, ok := discoverThermalSensorPaths(root)
	if !ok {
		cache.invalidate()
		return false
	}

	cache.paths = paths
	cache.initialized = true
	return true
}

func (cache *thermalSensorCache) read(root string) (float64, float64, float64, bool) {
	cache.mu.Lock()
	defer cache.mu.Unlock()

	// One retry is allowed if a cached sensor changes identity.
	for attempt := 0; attempt < 2; attempt++ {
		if !cache.initialized && !cache.discover(root) {
			return 0, 0, 0, false
		}

		cpu, cpuOK, cpuIncomplete, cpuChanged :=
			readThermalMaximum(cache.paths.cpu)
		if cpuChanged {
			cache.invalidate()
			continue
		}

		gpu, gpuOK, gpuIncomplete, gpuChanged :=
			readThermalMaximum(cache.paths.gpu)
		if gpuChanged {
			cache.invalidate()
			continue
		}

		battery, batteryOK, batteryIncomplete, batteryChanged :=
			readThermalMaximum(cache.paths.battery)
		if batteryChanged {
			cache.invalidate()
			continue
		}

		if !cpuOK || !gpuOK || !batteryOK {
			cache.invalidate()
			return 0, 0, 0, false
		}

		if cpuIncomplete || gpuIncomplete || batteryIncomplete {
			cache.invalidate()
			return 0, 0, 0, false
		}

		return cpu, gpu, battery, true
	}

	cache.invalidate()
	return 0, 0, 0, false
}
