package main

import (
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const (
	namespace   = "essendex"
	defaultPort = "9120"
	statusURL   = "https://status.esendex.com/"
)

var (
	componentStatus = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: namespace,
			Name:      "component_status",
			Help:      "Status of Essendex components (1 = operational, 0.5 = degraded, 0 = major outage)",
		},
		[]string{"group", "component"},
	)

	activeIncidents = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Namespace: namespace,
			Name:      "active_incidents_total",
			Help:      "Total number of active incidents",
		},
	)

	scrapeSuccess = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Namespace: namespace,
			Name:      "scrape_success",
			Help:      "Whether the last scrape was successful (1 = success, 0 = failure)",
		},
	)

	scrapeDuration = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Namespace: namespace,
			Name:      "scrape_duration_seconds",
			Help:      "Duration of the last scrape in seconds",
		},
	)
)

func init() {
	prometheus.MustRegister(componentStatus)
	prometheus.MustRegister(activeIncidents)
	prometheus.MustRegister(scrapeSuccess)
	prometheus.MustRegister(scrapeDuration)
}

type Collector struct {
	client *http.Client
}

func NewCollector() *Collector {
	return &Collector{
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (c *Collector) scrape() error {
	start := time.Now()
	defer func() {
		scrapeDuration.Set(time.Since(start).Seconds())
	}()

	resp, err := c.client.Get(statusURL)
	if err != nil {
		scrapeSuccess.Set(0)
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		scrapeSuccess.Set(0)
		return err
	}

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		scrapeSuccess.Set(0)
		return err
	}

	componentStatus.Reset()

	var incidentCount float64
	currentGroup := "default"

	doc.Find(".service-status").Each(func(i int, el *goquery.Selection) {
		classes, _ := el.Attr("class")

		name := strings.TrimSpace(el.Find("a").First().Text())
		if name == "" {
			name = strings.TrimSpace(el.Text())
			name = strings.Split(name, "\n")[0]
			name = strings.TrimSpace(name)
		}
		if name == "" {
			return
		}

		hasChildren := el.Find(".service-status--toggle-children").Length() > 0
		if hasChildren {
			currentGroup = name
			return
		}

		status := 1.0
		switch {
		case strings.Contains(classes, "status-type-major"):
			status = 0
			incidentCount++
		case strings.Contains(classes, "status-type-minor"):
			status = 0.5
		case strings.Contains(classes, "status-type-scheduled"):
			status = 0.5
		}

		componentStatus.WithLabelValues(sanitizeLabel(currentGroup), sanitizeLabel(name)).Set(status)
	})

	doc.Find(".incidents-table .incident").Each(func(i int, s *goquery.Selection) {
		classes, _ := s.Attr("class")
		if !strings.Contains(classes, "resolved") {
			incidentCount++
		}
	})

	activeIncidents.Set(incidentCount)
	scrapeSuccess.Set(1)

	return nil
}

func sanitizeLabel(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, " ", "_")
	s = strings.ReplaceAll(s, "-", "_")
	return s
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	collector := NewCollector()

	if err := collector.scrape(); err != nil {
		log.Printf("Initial scrape failed: %v", err)
	}

	go func() {
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if err := collector.scrape(); err != nil {
				log.Printf("Scrape failed: %v", err)
			}
		}
	}()

	http.Handle("/metrics", promhttp.Handler())
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<html>
<head><title>Esendex Exporter</title></head>
<body>
<h1>Esendex Status Exporter</h1>
<p><a href="/metrics">Metrics</a></p>
<p><a href="/health">Health</a></p>
</body>
</html>`))
	})

	log.Printf("Starting Esendex exporter on :%s", port)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
