package main

import "testing"

func TestWeeklyMinutes(t *testing.T) {
	tests := []struct {
		name          string
		days          int
		minutesPerDay int
		want          int
	}{
		{name: "regular plan", days: 5, minutesPerDay: 45, want: 225},
		{name: "no study days", days: 0, minutesPerDay: 45, want: 0},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := weeklyMinutes(test.days, test.minutesPerDay); got != test.want {
				t.Fatalf("weeklyMinutes(%d, %d) = %d, want %d",
					test.days, test.minutesPerDay, got, test.want)
			}
		})
	}
}
