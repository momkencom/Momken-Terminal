package mailer

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"time"
)

var ErrNotConfigured = errors.New("SMTP is not configured")

type Config struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
}

func (c Config) Enabled() bool {
	return strings.TrimSpace(c.Host) != "" && c.Port > 0 && strings.TrimSpace(c.From) != ""
}

func ConfigFromEnv() (Config, error) {
	config := Config{
		Host:     strings.TrimSpace(os.Getenv("SMTP_HOST")),
		Username: strings.TrimSpace(os.Getenv("SMTP_USERNAME")),
		Password: os.Getenv("SMTP_PASSWORD"),
		From:     strings.TrimSpace(os.Getenv("SMTP_FROM")),
	}
	portValue := strings.TrimSpace(os.Getenv("SMTP_PORT"))
	if config.Host == "" {
		if config.Username != "" || config.Password != "" || config.From != "" {
			return Config{}, errors.New("SMTP_HOST is required when SMTP settings are provided")
		}
		return Config{}, nil
	}
	if strings.ContainsAny(config.Host, " \r\n/") {
		return Config{}, errors.New("SMTP_HOST is invalid")
	}
	config.Port = 587
	if portValue != "" {
		port, err := strconv.Atoi(portValue)
		if err != nil || port < 1 || port > 65535 {
			return Config{}, errors.New("SMTP_PORT must be between 1 and 65535")
		}
		config.Port = port
	}
	if config.From == "" {
		return Config{}, errors.New("SMTP_FROM is required when SMTP is enabled")
	}
	from, err := mail.ParseAddress(config.From)
	if err != nil || from.Address == "" {
		return Config{}, errors.New("SMTP_FROM must be a valid email address")
	}
	if (config.Username == "") != (config.Password == "") {
		return Config{}, errors.New("SMTP_USERNAME and SMTP_PASSWORD must be configured together")
	}
	return config, nil
}

func Send(config Config, to, subject, body string) error {
	if !config.Enabled() {
		return ErrNotConfigured
	}
	from, err := mail.ParseAddress(config.From)
	if err != nil {
		return errors.New("SMTP sender address is invalid")
	}
	recipient, err := mail.ParseAddress(to)
	if err != nil || recipient.Address == "" || strings.ContainsAny(to, "\r\n") {
		return errors.New("recipient email address is invalid")
	}
	if strings.ContainsAny(subject, "\r\n") {
		return errors.New("email subject is invalid")
	}

	address := net.JoinHostPort(config.Host, strconv.Itoa(config.Port))
	connection, err := net.DialTimeout("tcp", address, 8*time.Second)
	if err != nil {
		return errors.New("could not connect to SMTP server")
	}
	defer connection.Close()
	_ = connection.SetDeadline(time.Now().Add(15 * time.Second))

	client, err := smtp.NewClient(connection, config.Host)
	if err != nil {
		return errors.New("could not initialize SMTP connection")
	}
	defer client.Close()
	if ok, _ := client.Extension("STARTTLS"); !ok {
		return errors.New("SMTP server must support STARTTLS")
	}
	if err := client.StartTLS(&tls.Config{ServerName: config.Host, MinVersion: tls.VersionTLS12}); err != nil {
		return errors.New("could not establish secure SMTP connection")
	}
	if config.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", config.Username, config.Password, config.Host)); err != nil {
			return errors.New("SMTP authentication failed")
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return errors.New("SMTP sender was rejected")
	}
	if err := client.Rcpt(recipient.Address); err != nil {
		return errors.New("SMTP recipient was rejected")
	}
	writer, err := client.Data()
	if err != nil {
		return errors.New("could not start SMTP message")
	}
	_, writeErr := fmt.Fprintf(writer, "From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s\r\n", from.Address, recipient.Address, subject, body)
	closeErr := writer.Close()
	if writeErr != nil || closeErr != nil {
		return errors.New("could not deliver SMTP message")
	}
	if err := client.Quit(); err != nil {
		return errors.New("SMTP server did not confirm message completion")
	}
	return nil
}
