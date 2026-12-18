package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func thermalTestZone(t *testing.T, root, zone, kind, value string) string {
	t.Helper()
	dir := filepath.Join(root, zone)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "type"), []byte(kind), 0644); err != nil {
		t.Fatal(err)
	}
	temp := filepath.Join(dir, "temp")
	if err := os.WriteFile(temp, []byte(value), 0644); err != nil {
		t.Fatal(err)
	}
	return temp
}

func thermalTestRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	thermalTestZone(t, root, "thermal_zone0", "cpu-little-usr", "45000")
	thermalTestZone(t, root, "thermal_zone1", "cpu-big-usr", "61000")
	thermalTestZone(t, root, "thermal_zone2", "gpuss-usr", "52000")
	thermalTestZone(t, root, "thermal_zone3", "battery", "39000")
	return root
}

func TestThermalCacheFreshReadingsAndMaximum(t *testing.T) {
	root := thermalTestRoot(t)
	thermalTestZone(t, root, "not_a_thermal_zone", "cpu-extra-usr", "99000")

	var cache thermalSensorCache
	cpu, gpu, battery, ok := cache.read(root)
	if !ok || cpu != 61 || gpu != 52 || battery != 39 {
		t.Fatalf("first read = %v, %v, %v, %v", cpu, gpu, battery, ok)
	}

	path := filepath.Join(root, "thermal_zone1", "temp")
	if err := os.WriteFile(path, []byte("72000"), 0644); err != nil {
		t.Fatal(err)
	}

	cpu, gpu, battery, ok = cache.read(root)
	if !ok || cpu != 72 || gpu != 52 || battery != 39 {
		t.Fatalf("fresh read = %v, %v, %v, %v", cpu, gpu, battery, ok)
	}
}

func TestThermalCacheInvalidationAndRecovery(t *testing.T) {
	root := thermalTestRoot(t)
	var cache thermalSensorCache

	if _, _, _, ok := cache.read(root); !ok {
		t.Fatal("initial discovery failed")
	}

	missing := filepath.Join(root, "thermal_zone1", "temp")
	if err := os.Remove(missing); err != nil {
		t.Fatal(err)
	}

	cpu, _, _, ok := cache.read(root)
	if !ok || cpu != 45 {
		t.Fatalf("remaining valid sensor should be used: cpu=%v ok=%v", cpu, ok)
	}
	if cache.initialized {
		t.Fatal("cache should be invalidated after an unreadable path")
	}

	if err := os.WriteFile(missing, []byte("80000"), 0644); err != nil {
		t.Fatal(err)
	}

	cpu, _, _, ok = cache.read(root)
	if !ok || cpu != 80 {
		t.Fatalf("cache recovery failed: cpu=%v ok=%v", cpu, ok)
	}
}

func TestThermalCacheConcurrentReads(t *testing.T) {
	root := thermalTestRoot(t)
	var cache thermalSensorCache
	var wg sync.WaitGroup
	errs := make(chan error, 16)

	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				cpu, gpu, battery, ok := cache.read(root)
				if !ok || cpu != 61 || gpu != 52 || battery != 39 {
					errs <- fmt.Errorf("unexpected readings: %v %v %v ok=%v", cpu, gpu, battery, ok)
					return
				}
			}
		}()
	}

	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func BenchmarkThermalCacheCachedRead(b *testing.B) {
	root := b.TempDir()
	thermalBenchmarkSetup(b, root)

	var cache thermalSensorCache
	if _, _, _, ok := cache.read(root); !ok {
		b.Fatal("initial cache discovery failed")
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if _, _, _, ok := cache.read(root); !ok {
			b.Fatal("cached read failed")
		}
	}
}

func BenchmarkThermalCacheUncachedRead(b *testing.B) {
	root := b.TempDir()
	thermalBenchmarkSetup(b, root)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		paths, ok := discoverThermalSensorPaths(root)
		if !ok {
			b.Fatal("sensor discovery failed")
		}

		_, cpuOK, cpuIncomplete := readThermalMaximum(paths.cpu)
		_, gpuOK, gpuIncomplete := readThermalMaximum(paths.gpu)
		_, batteryOK, batteryIncomplete := readThermalMaximum(paths.battery)

		if !cpuOK || !gpuOK || !batteryOK ||
			cpuIncomplete || gpuIncomplete || batteryIncomplete {
			b.Fatal("uncached sensor read failed")
		}
	}
}

func thermalBenchmarkSetup(b *testing.B, root string) {
	b.Helper()

	zones := []struct {
		zone string
		kind string
		temp string
	}{
		{"thermal_zone0", "cpu-little-usr", "45000"},
		{"thermal_zone1", "cpu-big-usr", "61000"},
		{"thermal_zone2", "gpuss-usr", "52000"},
		{"thermal_zone3", "battery", "39000"},
	}

	for _, zone := range zones {
		dir := filepath.Join(root, zone.zone)
		if err := os.MkdirAll(dir, 0755); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "type"), []byte(zone.kind), 0644); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "temp"), []byte(zone.temp), 0644); err != nil {
			b.Fatal(err)
		}
	}
}
