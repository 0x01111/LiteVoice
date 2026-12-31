package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	defaultAmapBaseURL = "https://restapi.amap.com/v3"
	defaultAdcode      = "440300"
	weatherCityFile    = "weather-city"
)

type weatherClient struct {
	key     string
	baseURL string
	dataDir string
	http    *http.Client
	now     func() time.Time
}

func newWeatherClient(key, dataDir string, hc *http.Client, now func() time.Time) *weatherClient {
	return &weatherClient{
		key:     strings.TrimSpace(key),
		baseURL: defaultAmapBaseURL,
		dataDir: dataDir,
		http:    hc,
		now:     now,
	}
}

type amapData struct {
	Status, Infocode, Adcode string
	Districts                []struct{ Name, Adcode string }
	Lives                    []struct{ City, Weather, Temperature, Humidity string }
	Forecasts                []struct {
		City  string
		Casts []struct{ Date, Dayweather, Nightweather, Daytemp, Nighttemp string }
	}
}

func (w *weatherClient) cityPath() string {
	if w.dataDir == "" || w.dataDir == "." {
		return weatherCityFile
	}
	return filepath.Join(w.dataDir, weatherCityFile)
}

func (w *weatherClient) amap(ctx context.Context, path string, q url.Values) (v amapData) {
	q.Set("key", w.key)
	c, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	base := w.baseURL
	if base == "" {
		base = defaultAmapBaseURL
	}
	req, err := http.NewRequestWithContext(c, "GET", strings.TrimRight(base, "/")+"/"+path+"?"+q.Encode(), nil)
	if err != nil {
		return
	}
	hc := w.http
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, e := hc.Do(req)
	if e != nil {
		return
	}
	defer resp.Body.Close()
	if json.NewDecoder(resp.Body).Decode(&v) != nil || v.Status != "1" {
		fmt.Println("weather unavailable", v.Infocode)
		v.Status = ""
	}
	return
}

var (
	weatherAsk = regexp.MustCompile(`^(?:查询一下|查询|查一下|查查|查|看看|告诉我)?(.*?)(?:天气预报|天气如何|天气怎么样|天气怎样|天气|气温多少度|气温多少|多少度|气温|会不会下雨|会下雨吗|下雨吗|要带伞吗)(?:呢|啊|吗)?$`)
	cityName   = regexp.MustCompile(`^[\p{Han}]{2,12}$`)
	codeOK     = regexp.MustCompile(`^[0-9]{6}$`)
)

func (w *weatherClient) handle(ctx context.Context, q string) string {
	if w == nil {
		return ""
	}
	set := strings.HasPrefix(q, "设置天气城市为")
	m := weatherAsk.FindStringSubmatch(q)
	if !set && m == nil {
		return ""
	}
	var city string
	if set {
		city = strings.TrimPrefix(q, "设置天气城市为")
	} else {
		city = m[1]
	}
	day := 0
	for i, d := range []string{"今天", "明天", "后天", "大后天"} {
		if strings.Contains(q, d) {
			day = i
		}
	}
	city = strings.NewReplacer("大后天", "", "后天", "", "明天", "", "今天", "", "现在", "", "当前", "", "当地", "", "本地", "", "这里", "", "的", "").Replace(city)
	if city != "" && !cityName.MatchString(city) {
		return ""
	}
	if w.key == "" {
		return "高德天气尚未配置。"
	}
	code := ""
	if city == "" {
		b, _ := os.ReadFile(w.cityPath())
		code = strings.TrimSpace(string(b))
		if !codeOK.MatchString(code) {
			code = defaultAdcode
		}
	} else if city == "深圳" || city == "深圳市" {
		code = defaultAdcode
	} else {
		v := w.amap(ctx, "config/district", url.Values{"keywords": {city}, "subdistrict": {"0"}})
		for _, d := range v.Districts {
			if d.Name == city || strings.TrimRight(d.Name, "市县区") == city {
				if code != "" && code != d.Adcode {
					return "有多个同名地区，请说完整城市名。"
				}
				code = d.Adcode
			}
		}
	}
	if !codeOK.MatchString(code) {
		return "没能确定地区，请说城市名，比如杭州今天天气怎么样。"
	}
	if set {
		if os.WriteFile(w.cityPath(), []byte(code), 0600) != nil {
			return "保存城市失败。"
		}
		return "天气城市已设为" + city + "。"
	}
	ext := "base"
	if day > 0 || strings.Contains(q, "预报") || strings.Contains(q, "雨") || strings.Contains(q, "伞") {
		ext = "all"
	}
	v := w.amap(ctx, "weather/weatherInfo", url.Values{"city": {code}, "extensions": {ext}})
	if v.Status == "1" && len(v.Lives) > 0 {
		x := v.Lives[0]
		return fmt.Sprintf("%s现在%s，气温%s摄氏度，湿度百分之%s。", x.City, x.Weather, x.Temperature, x.Humidity)
	}
	if v.Status == "1" && len(v.Forecasts) > 0 {
		f := v.Forecasts[0]
		nowFn := w.now
		if nowFn == nil {
			nowFn = time.Now
		}
		for _, x := range f.Casts {
			if x.Date == nowFn().AddDate(0, 0, day).Format("2006-01-02") {
				return fmt.Sprintf("%s%s白天%s，夜间%s，气温%s到%s摄氏度。", f.City, []string{"今天", "明天", "后天", "大后天"}[day], x.Dayweather, x.Nightweather, x.Nighttemp, x.Daytemp)
			}
		}
	}
	return "高德暂时没有返回这个地区的天气，请稍后再试。"
}
