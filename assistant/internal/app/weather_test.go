package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"xiaoya/internal/reminder"
)

func TestWeatherLiveForecastAndSetCity(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/config/district":
			if r.URL.Query().Get("keywords") == "杭州" {
				io.WriteString(w, `{"status":"1","districts":[{"name":"杭州市","adcode":"330100"}]}`)
				return
			}
			io.WriteString(w, `{"status":"1","districts":[]}`)
		case "/weather/weatherInfo":
			if r.URL.Query().Get("extensions") == "all" {
				io.WriteString(w, `{"status":"1","forecasts":[{"city":"杭州市","casts":[{"date":"2026-12-31","dayweather":"晴","nightweather":"多云","daytemp":"15","nighttemp":"6"},{"date":"2027-01-01","dayweather":"小雨","nightweather":"阴","daytemp":"12","nighttemp":"5"}]}]}`)
				return
			}
			io.WriteString(w, `{"status":"1","lives":[{"city":"深圳市","weather":"晴","temperature":"22","humidity":"60"}]}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()

	now := func() time.Time { return time.Date(2026, 12, 31, 10, 0, 0, 0, reminder.Zone) }
	c := newWeatherClient("test-key", t.TempDir(), srv.Client(), now)
	c.baseURL = srv.URL

	if got := c.handle(context.Background(), "今天吃什么"); got != "" {
		t.Fatalf("unexpected weather match: %q", got)
	}
	if got := c.handle(context.Background(), "今天天气怎么样"); !strings.Contains(got, "深圳市现在晴") {
		t.Fatalf("unexpected live weather: %q", got)
	}
	if got := c.handle(context.Background(), "设置天气城市为杭州"); got != "天气城市已设为杭州。" {
		t.Fatalf("unexpected set city reply: %q", got)
	}
	if got := c.handle(context.Background(), "明天天气怎么样"); !strings.Contains(got, "杭州市明天白天小雨") {
		t.Fatalf("unexpected forecast: %q", got)
	}
}

func TestWeatherUnconfiguredKey(t *testing.T) {
	c := newWeatherClient("", t.TempDir(), nil, time.Now)
	if got := c.handle(context.Background(), "深圳天气"); got != "高德天气尚未配置。" {
		t.Fatalf("unexpected reply: %q", got)
	}
}
