package main

import (
	"crypto/tls"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	ip2       = "192.168.0.108" // IP-адрес камеры
	username2 = "admin"         // Логин
	password2 = "Adminuuvz"     // Пароль
)

const (
	ip       = "192.168.0.131"   // IP-адрес камеры
	username = "admin"           // Логин
	password = "tlJwpbo6"        // Пароль
	baseURL  = "/webcapture.jpg" // Базовый URL для снимков
)

func main() {
	qualityOptions := []struct {
		name   string
		params map[string]string
	}{
		{"default", map[string]string{"command": "snap", "channel": "1"}},
		{"high_quality", map[string]string{"command": "snap", "channel": "1", "quality": "100"}},
		{"full_hd", map[string]string{"command": "snap", "channel": "1", "resolution": "1920x1080"}},
		{"no_compression", map[string]string{"command": "snap", "channel": "1", "compression": "0"}},
	}

	// 2. Пробуем все варианты качества
	for _, option := range qualityOptions {
		filename := fmt.Sprintf("snapshot_%s.jpg", option.name)
		url := buildURL(option.params)

		log.Printf("Пробуем вариант %s: %s", option.name, url)

		if err := saveSnapshot(url, filename); err != nil {
			log.Printf("Ошибка (%s): %v", option.name, err)
			continue
		}

		log.Printf("Успешно сохранено как %s", filename)
	}
}

func buildURL(params map[string]string) string {
	base := fmt.Sprintf("http://%s%s?", ip, baseURL)
	query := ""

	for key, value := range params {
		query += fmt.Sprintf("&%s=%s", key, value)
	}

	// Добавляем авторизацию
	query += fmt.Sprintf("&user=%s&password=%s", username, password)

	return base + query[1:] // Убираем первый &
}

func saveSnapshot(url string, filename string) error {
	// Создаем кастомный HTTP-клиент
	client := &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			DialContext: (&net.Dialer{
				Timeout:   30 * time.Second,
				KeepAlive: 30 * time.Second,
				DualStack: true,
			}).DialContext,
		},
	}

	// Создаем запрос
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return fmt.Errorf("ошибка создания запроса: %v", err)
	}

	// Добавляем заголовки для лучшего качества
	req.Header.Add("Accept", "image/jpeg;q=1.0,*/*;q=0.8")
	req.Header.Add("Cache-Control", "no-cache")

	// Выполняем запрос
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("ошибка запроса: %v", err)
	}
	defer resp.Body.Close()

	// Проверяем статус
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP ошибка: %s", resp.Status)
	}

	// Проверяем тип содержимого
	contentType := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "image/jpeg") {
		return fmt.Errorf("неожиданный Content-Type: %s", contentType)
	}

	// Создаем файл
	file, err := os.Create(filename)
	if err != nil {
		return fmt.Errorf("ошибка создания файла: %v", err)
	}
	defer file.Close()

	// Копируем данные
	if _, err := io.Copy(file, resp.Body); err != nil {
		return fmt.Errorf("ошибка сохранения: %v", err)
	}

	// Проверяем размер файла
	fileInfo, err := file.Stat()
	if err != nil {
		return fmt.Errorf("ошибка проверки размера: %v", err)
	}

	if fileInfo.Size() < 1024 { // Минимальный размер для JPEG
		return fmt.Errorf("слишком маленький файл (%d байт)", fileInfo.Size())
	}

	log.Printf("Сохранен снимок %s (%s)", filename, formatFileSize(fileInfo.Size()))
	return nil
}

func formatFileSize(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d байт", size)
	} else if size < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(size)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(size)/(1024*1024))
}
