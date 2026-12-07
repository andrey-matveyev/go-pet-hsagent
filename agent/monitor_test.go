package main

import (
	"context"
	"testing"
)

// --- Тесты мониторинга батареи ---

func TestBatteryMonitoring_StatusChange(t *testing.T) {
	mock := NewMockSystemRunner()
	mock.files["/sys/class/power_supply/BAT0/capacity"] = "80\n"
	mock.files["/sys/class/power_supply/BAT0/status"] = "Discharging\n"

	srv := setupTestServer(mock)
	task := &BatteryTask{s: srv}

	// Инициализация (первый вызов не должен генерировать алерт)
	alerted, _, _ := task.Check(context.Background())
	if alerted {
		t.Error("Expected no alert on first call")
	}

	// Симулируем подключение зарядного устройства
	mock.files["/sys/class/power_supply/BAT0/status"] = "Charging\n"

	alerted, message, _ := task.Check(context.Background())
	if !alerted {
		t.Error("Expected battery status change alert")
		return
	}
	expected := "Battery - charging (80%)"
	if message != expected {
		t.Errorf("Unexpected message: %q, expected %q", message, expected)
	}
}

// --- Тесты мониторинга CPU и гистерезиса ---

func TestCpuMonitoring_OverheatAndHysteresis(t *testing.T) {
	mock := NewMockSystemRunner()
	srv := setupTestServer(mock)
	task := &CPUTask{s: srv}

	// 1. Нормальная температура (60°C)
	mock.files["/sys/class/thermal/thermal_zone0/temp"] = "60000\n"
	alerted, _, _ := task.Check(context.Background())
	if alerted {
		t.Error("Expected no alert at 60°C")
	}

	// 2. Перегрев (75°C > порог 70°C)
	mock.files["/sys/class/thermal/thermal_zone0/temp"] = "75000\n"
	alerted, message, _ := task.Check(context.Background())
	if !alerted {
		t.Error("Expected cpu overheat alert at 75°C")
		return
	}
	if message != "CPU overheating! Temperature: 75.0°C (Threshold: 70.0°C)" {
		t.Errorf("Unexpected message: %q", message)
	}

	// 3. Небольшое снижение (67°C) — аларм ВСЕ ЕЩЕ активен (гистерезис 70-5 = 65°C)
	mock.files["/sys/class/thermal/thermal_zone0/temp"] = "67000\n"
	alerted, _, _ = task.Check(context.Background())
	if alerted {
		t.Error("Alert should not repeat at 67°C (still above hysteresis threshold)")
	}

	// 4. Охлаждение до нормы (62°C < 65°C) — аларм сбрасывается
	mock.files["/sys/class/thermal/thermal_zone0/temp"] = "62000\n"
	alerted, message, _ = task.Check(context.Background())
	if !alerted {
		t.Error("Expected cpu normal alert at 62°C")
		return
	}
	expected := "CPU temperature normal: 62.0°C"
	if message != expected {
		t.Errorf("Expected normal event, got %q", message)
	}
}

// --- Тест низкого заряда батареи ---

func TestBatteryMonitoring_LowBattery(t *testing.T) {
	mock := NewMockSystemRunner()
	mock.files["/sys/class/power_supply/BAT0/capacity"] = "80\n"
	mock.files["/sys/class/power_supply/BAT0/status"] = "Discharging\n"

	srv := setupTestServer(mock)
	task := &BatteryTask{s: srv}

	// Инициализация
	if _, _, err := task.Check(context.Background()); err != nil {
		t.Fatal(err)
	}

	// Падение заряда до 20%
	mock.files["/sys/class/power_supply/BAT0/capacity"] = "20\n"

	alerted, message, _ := task.Check(context.Background())
	if !alerted {
		t.Error("Expected low battery alert at 20%")
		return
	}
	expected := "Low battery: 20% (Discharging)"
	if message != expected {
		t.Errorf("Unexpected message: %q, expected %q", message, expected)
	}
}
