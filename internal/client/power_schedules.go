package client

import (
	"context"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // Terraform providers can run on hosts without system zoneinfo.
)

var powerDays = []string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}

type PowerSchedule struct {
	ID                          int64
	Name, Description, Timezone string
	Enabled, StopOnly           bool
	Hours                       map[string]string
}

const fullDay = "00:00-24:00"

var clockTime = regexp.MustCompile("^(?:[01][0-9]|2[0-3]):[0-5][0-9]$")

func validPowerWindow(h string) bool {
	if h == "00:00-00:00" {
		return true
	}
	on, off, _ := strings.Cut(h, "-")
	return h != fullDay && clockTime.MatchString(on) && (clockTime.MatchString(off) || off == "24:00") && on < off
}

func (s PowerSchedule) Validate() error {
	if strings.TrimSpace(s.Name) == "" {
		return fmt.Errorf("schedule name must not be empty")
	}
	if _, err := time.LoadLocation(s.Timezone); err != nil || s.Timezone == "" || s.Timezone == "Local" {
		return fmt.Errorf("use an IANA time zone such as Africa/Lagos")
	}
	for day, h := range s.Hours {
		if !slices.Contains(powerDays, day) {
			return fmt.Errorf("invalid weekday %q, use lowercase English weekday names", day)
		}
		if !validPowerWindow(h) {
			return fmt.Errorf("%s must use HH:MM-HH:MM with the end after the start or 00:00-00:00. Omit all-day windows", day)
		}
	}
	return nil
}

// MTN retains omitted days on PUT. Reset removed entries to the all-day default.
func (s PowerSchedule) body() map[string]any {
	kind := "power"
	if s.StopOnly {
		kind = "power off"
	}
	b := map[string]any{
		"name": s.Name, "description": s.Description, "enabled": s.Enabled,
		"scheduleType": kind, "scheduleTimezone": s.Timezone,
	}
	for _, d := range powerDays {
		h := s.Hours[d]
		if h == "" {
			h = fullDay
		}
		on, off, _ := strings.Cut(h, "-")
		for k, t := range map[string]string{"On": on, "Off": off} {
			hour, _, _ := strings.Cut(t, ":")
			b[d+k], _ = strconv.Atoi(hour)
			b[d+k+"Time"] = t
		}
	}
	return map[string]any{"schedule": b}
}

func (c *Client) GetPowerSchedule(ctx context.Context, id int64) (*PowerSchedule, error) {
	wire, err := getByID[map[string]any](c, ctx, fmt.Sprintf("/power-schedules/%d", id), "schedule")
	if err != nil {
		return nil, err
	}
	row := *wire
	name, _ := row["name"].(string)
	zone, _ := row["scheduleTimezone"].(string)
	desc, _ := row["description"].(string)
	enabled, ok := row["enabled"].(bool)
	kind, _ := row["scheduleType"].(string)
	if id <= 0 || row["id"] != float64(id) || !ok || (kind != "power" && kind != "power off") {
		return nil, fmt.Errorf("invalid power schedule response for %d", id)
	}
	s := &PowerSchedule{ID: id, Name: name, Description: desc, Timezone: zone, Enabled: enabled, StopOnly: kind == "power off", Hours: map[string]string{}}
	for _, day := range powerDays {
		on, _ := row[day+"OnTime"].(string)
		off, _ := row[day+"OffTime"].(string)
		if h := on + "-" + off; h != fullDay {
			s.Hours[day] = h
		}
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return s, nil
}

// Preserve the ID for recovery if a create succeeds but verification fails.
func (c *Client) SavePowerSchedule(ctx context.Context, s PowerSchedule) (int64, error) {
	if err := s.Validate(); err != nil {
		return 0, err
	}
	if s.ID == 0 {
		obj, err := createObj[ObjectRef](c, ctx, "/power-schedules", "schedule", s.body())
		if err != nil {
			return 0, err
		}
		if obj.ID <= 0 {
			return 0, fmt.Errorf("power schedule creation returned no ID")
		}
		s.ID = obj.ID
	} else if err := c.put(ctx, fmt.Sprintf("/power-schedules/%d", s.ID), s.body(), nil); err != nil {
		return s.ID, err
	}
	got, err := c.GetPowerSchedule(ctx, s.ID)
	if err != nil {
		return s.ID, err
	}
	if !reflect.DeepEqual(*got, s) {
		return s.ID, fmt.Errorf("MTN did not confirm all settings of power schedule %d", s.ID)
	}
	return s.ID, nil
}

func (c *Client) DeletePowerSchedule(ctx context.Context, id int64) error {
	if err := c.delete(ctx, fmt.Sprintf("/power-schedules/%d", id), nil); err != nil {
		return err
	}
	_, err := c.GetPowerSchedule(ctx, id)
	if IsNotFound(err) {
		return nil
	}
	if err == nil {
		return fmt.Errorf("power schedule %d still exists after deletion", id)
	}
	return err
}
