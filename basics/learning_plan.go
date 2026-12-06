package main

import "fmt"

func main() {
	days := 5
	minutesPerDay := 45
	totalMinutes := weeklyMinutes(days, minutesPerDay)

	fmt.Printf("weeklyMinutes=%d\n", totalMinutes)
	fmt.Printf("weeklyHours=%.2f\n", hoursFromMinutes(totalMinutes))
}

func weeklyMinutes(days, minutesPerDay int) int {
	return days * minutesPerDay
}

func hoursFromMinutes(minutes int) float64 {
	return float64(minutes) / 60
}
