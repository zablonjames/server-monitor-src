package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/smtp"
	"os"
	"runtime"
	"strings"
	"time"
)

// Configuration structure
type Config struct {
	SMTPHost     string `json:"smtp_host"`
	SMTPPort     string `json:"smtp_port"`
	EmailFrom    string `json:"email_from"`
	EmailTo      string `json:"email_to"`
	EmailPass    string `json:"email_password"`
	SlackWebhook string `json:"slack_webhook"`
	Threshold    int    `json:"threshold"`
}

// Alert structure
type Alert struct {
	Type      string
	Message   string
	Timestamp time.Time
	Value     float64
}

// Monitor structure to hold monitoring data
type Monitor struct {
	CPUUsage    float64
	RAMUsage    float64
	DiskUsage   float64
	Alerts      []Alert
	Config      Config
	Logger      *log.Logger
}

func main() {
	// Initialize logger
	logFile, err := setupLogging()
	if err != nil {
		log.Fatalf("Failed to setup logging: %v", err)
	}
	defer logFile.Close()

	logger := log.New(io.MultiWriter(os.Stdout, logFile), "MONITOR: ", log.Ldate|log.Ltime|log.Lshortfile)

	// Load configuration
	config, err := loadConfig()
	if err != nil {
		logger.Fatalf("Failed to load config: %v", err)
	}

	monitor := &Monitor{
		Config: config,
		Logger: logger,
	}

	monitor.Logger.Println("Server monitoring started...")
	monitor.Logger.Printf("Alert threshold: %d%%", config.Threshold)

	// Start monitoring loop
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			monitor.checkResources()
		}
	}
}

func setupLogging() (*os.File, error) {
	// Create logs directory if it doesn't exist
	if err := os.MkdirAll("logs", 0755); err != nil {
		return nil, err
	}

	// Create log file with timestamp
	logFileName := fmt.Sprintf("logs/monitor_%s.log", time.Now().Format("2006-01-02"))
	logFile, err := os.OpenFile(logFileName, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		return nil, err
	}

	return logFile, nil
}

func loadConfig() (Config, error) {
	var config Config

	// Check if config file exists
	if _, err := os.Stat("config.json"); os.IsNotExist(err) {
		// Create default config
		config = Config{
			SMTPHost:     "smtp.gmail.com",
			SMTPPort:     "587",
			EmailFrom:    "your-email@gmail.com",
			EmailTo:      "alerts@yourcompany.com",
			EmailPass:    "your-app-password",
			SlackWebhook: "https://hooks.slack.com/services/YOUR/WEBHOOK/URL",
			Threshold:    75,
		}

		// Save default config
		configData, err := json.MarshalIndent(config, "", "  ")
		if err != nil {
			return config, err
		}

		if err := os.WriteFile("config.json", configData, 0644); err != nil {
			return config, err
		}

		fmt.Println("Default config.json created. Please update it with your settings.")
		os.Exit(1)
	}

	// Load existing config
	configData, err := os.ReadFile("config.json")
	if err != nil {
		return config, err
	}

	if err := json.Unmarshal(configData, &config); err != nil {
		return config, err
	}

	return config, nil
}

func (m *Monitor) checkResources() {
	m.Logger.Println("Checking server resources...")

	// Clear previous alerts
	m.Alerts = nil

	// Check CPU usage
	cpuUsage, err := m.getCPUUsage()
	if err != nil {
		m.Logger.Printf("Error getting CPU usage: %v", err)
	} else {
		m.CPUUsage = cpuUsage
		m.Logger.Printf("CPU Usage: %.2f%%", cpuUsage)
		if cpuUsage > float64(m.Config.Threshold) {
			m.triggerAlert("CPU", fmt.Sprintf("CPU usage is at %.2f%% - exceeds threshold of %d%%", cpuUsage, m.Config.Threshold), cpuUsage)
		}
	}

	// Check RAM usage
	ramUsage, err := m.getRAMUsage()
	if err != nil {
		m.Logger.Printf("Error getting RAM usage: %v", err)
	} else {
		m.RAMUsage = ramUsage
		m.Logger.Printf("RAM Usage: %.2f%%", ramUsage)
		if ramUsage > float64(m.Config.Threshold) {
			m.triggerAlert("RAM", fmt.Sprintf("RAM usage is at %.2f%% - exceeds threshold of %d%%", ramUsage, m.Config.Threshold), ramUsage)
		}
	}

	// Check Disk usage
	diskUsage, err := m.getDiskUsage()
	if err != nil {
		m.Logger.Printf("Error getting Disk usage: %v", err)
	} else {
		m.DiskUsage = diskUsage
		m.Logger.Printf("Disk Usage: %.2f%%", diskUsage)
		if diskUsage > float64(m.Config.Threshold) {
			m.triggerAlert("Disk", fmt.Sprintf("Disk usage is at %.2f%% - exceeds threshold of %d%%", diskUsage, m.Config.Threshold), diskUsage)
		}
	}

	// Send alerts if any
	if len(m.Alerts) > 0 {
		m.sendAlerts()
	} else {
		m.Logger.Println("All resources are within normal limits")
	}
}

func (m *Monitor) getCPUUsage() (float64, error) {
	// This is a simplified implementation
	// In production, you might want to use gopsutil package for more accurate readings
	var stat runtime.MemStats
	runtime.ReadMemStats(&stat)
	
	// Simulate CPU usage calculation
	// Note: For accurate CPU monitoring, consider using github.com/shirou/gopsutil/cpu
	return float64(stat.Alloc) / 1024 / 1024, error(nil) // Simplified metric
}

func (m *Monitor) getRAMUsage() (float64, error) {
	var stat runtime.MemStats
	runtime.ReadMemStats(&stat)
	
	// Calculate RAM usage percentage
	totalRAM := float64(stat.Sys) / 1024 / 1024 / 1024 // Convert to GB
	usedRAM := float64(stat.Alloc) / 1024 / 1024 / 1024 // Convert to GB
	
	if totalRAM > 0 {
		return (usedRAM / totalRAM) * 100, nil
	}
	return 0, fmt.Errorf("could not calculate RAM usage")
}

func (m *Monitor) getDiskUsage() (float64, error) {
	// Check disk usage of root directory
	var stat syscall.Statfs_t
	err := syscall.Statfs("/", &stat)
	if err != nil {
		return 0, err
	}

	// Calculate disk usage percentage
	total := stat.Blocks * uint64(stat.Bsize)
	available := stat.Bavail * uint64(stat.Bsize)
	used := total - available

	return (float64(used) / float64(total)) * 100, nil
}

func (m *Monitor) triggerAlert(alertType, message string, value float64) {
	alert := Alert{
		Type:      alertType,
		Message:   message,
		Timestamp: time.Now(),
		Value:     value,
	}
	m.Alerts = append(m.Alerts, alert)
	m.Logger.Printf("ALERT: %s", message)
}

func (m *Monitor) sendAlerts() {
	m.Logger.Printf("Sending %d alert(s)...", len(m.Alerts))

	// Prepare alert message
	var alertMessages []string
	for _, alert := range m.Alerts {
		alertMessages = append(alertMessages, fmt.Sprintf("[%s] %s", alert.Type, alert.Message))
	}

	fullMessage := strings.Join(alertMessages, "\n")

	// Send email alert
	if err := m.sendEmailAlert(fullMessage); err != nil {
		m.Logger.Printf("Failed to send email alert: %v", err)
	} else {
		m.Logger.Println("Email alert sent successfully")
	}

	// Send Slack alert
	if err := m.sendSlackAlert(fullMessage); err != nil {
		m.Logger.Printf("Failed to send Slack alert: %v", err)
	} else {
		m.Logger.Println("Slack alert sent successfully")
	}
}

func (m *Monitor) sendEmailAlert(message string) error {
	if m.Config.EmailFrom == "your-email@gmail.com" || m.Config.EmailPass == "your-app-password" {
		return fmt.Errorf("email configuration not set")
	}

	// Email content
	subject := "Server Alert: High Resource Usage Detected"
	body := fmt.Sprintf("Server Monitoring Alert\n\nTime: %s\n\nAlerts:\n%s\n\nPlease check your server immediately.", time.Now().Format("2006-01-02 15:04:05"), message)

	// SMTP authentication
	auth := smtp.PlainAuth("", m.Config.EmailFrom, m.Config.EmailPass, m.Config.SMTPHost)

	// Email headers
	headers := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\n\r\n", m.Config.EmailFrom, m.Config.EmailTo, subject)
	fullMessage := headers + body

	// Send email
	err := smtp.SendMail(
		m.Config.SMTPHost+":"+m.Config.SMTPPort,
		auth,
		m.Config.EmailFrom,
		[]string{m.Config.EmailTo},
		[]byte(fullMessage),
	)

	return err
}

func (m *Monitor) sendSlackAlert(message string) error {
	if m.Config.SlackWebhook == "https://hooks.slack.com/services/YOUR/WEBHOOK/URL" {
		return fmt.Errorf("Slack webhook not configured")
	}

	// Slack message payload
	payload := map[string]interface{}{
		"text": fmt.Sprintf("🚨 *Server Alert*\n*Time:* %s\n*Alerts:*\n```%s```", time.Now().Format("2006-01-02 15:04:05"), message),
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	// Send to Slack webhook
	resp, err := http.Post(m.Config.SlackWebhook, "application/json", strings.NewReader(string(jsonData)))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Slack API returned non-200 status: %d", resp.StatusCode)
	}

	return nil
}
