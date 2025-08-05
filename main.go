package main

import (
	"crypto/tls"
	"fmt"
	"github.com/otiai10/gosseract/v2"
	"gocv.io/x/gocv"
	"io/ioutil"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/icholy/digest"
	onvif_device "github.com/use-go/onvif"
	"github.com/use-go/onvif/media"
	xsd_onvif "github.com/use-go/onvif/xsd/onvif"
)

const (
	ip       = "192.168.0.108" // IP-адрес камеры
	username = "admin"         // Логин
	password = "Adminuuvz"     // Пароль
)

func main() {
	os.Setenv("CGO_CXXFLAGS", "-IC:/tools/opencv/build/include")
	os.Setenv("CGO_LDFLAGS", "-LC:/tools/opencv/build/x64/vc15/lib -lopencv_world455")
	// 1. Подключение к камере с таймаутом
	dev, err := onvif_device.NewDevice(onvif_device.DeviceParams{
		Xaddr:      ip + ":80",
		Username:   username,
		Password:   password,
		HttpClient: &http.Client{Timeout: 5 * time.Second},
	})
	if err != nil {
		log.Fatalf("Ошибка подключения: %v", err)
	}
	log.Println("ONVIF подключение успешно")

	// 2. Получение профиля
	profileToken, err := getFirstProfileToken(dev)
	if err != nil {
		log.Fatalf("Ошибка получения профиля: %v", err)
	}
	log.Printf("Используем профиль: %s", profileToken)

	// 3. Получение URI снимка
	snapshotURI, err := getMediaSnapshotURI(dev, profileToken)
	if err != nil {
		log.Fatalf("Ошибка получения URI: %v", err)
	}
	log.Printf("URI снимка: %s", snapshotURI)

	// Пробуем разные варианты URL
	urisToTry := []string{
		snapshotURI,
		strings.Replace(snapshotURI, "/onvif/snapshot", "/snapshot.jpg", 1),
		strings.Replace(snapshotURI, "/onvif/snapshot", "/cgi-bin/snapshot.cgi", 1),
	}

	// Перебираем возможные варианты URL
	for _, uri := range urisToTry {
		log.Printf("Пробуем URI: %s", uri)
		err = saveSnapshot(uri, "snapshot.jpg")
		if err == nil {
			log.Println("Снимок успешно сохранен!")
			//recognize()
			return
		}
		log.Printf("Ошибка: %v", err)
	}

	log.Fatalf("Не удалось получить снимок после попыток")
}

func getFirstProfileToken(dev *onvif_device.Device) (xsd_onvif.ReferenceToken, error) {
	resp, err := dev.CallMethod(media.GetProfiles{})
	if err != nil {
		return "", fmt.Errorf("ошибка запроса: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP статус: %s", resp.Status)
	}

	body, _ := ioutil.ReadAll(resp.Body)
	log.Printf("Ответ GetProfiles: %s", string(body))

	// Упрощенный парсинг для примера
	if tokenStart := strings.Index(string(body), "token=\""); tokenStart > 0 {
		token := string(body)[tokenStart+7:]
		if tokenEnd := strings.Index(token, "\""); tokenEnd > 0 {
			return xsd_onvif.ReferenceToken(token[:tokenEnd]), nil
		}
	}

	return "", fmt.Errorf("не найден token профиля")
}

func getMediaSnapshotURI(dev *onvif_device.Device, token xsd_onvif.ReferenceToken) (string, error) {
	resp, err := dev.CallMethod(media.GetSnapshotUri{
		ProfileToken: token,
	})
	if err != nil {
		return "", fmt.Errorf("ошибка запроса: %v", err)
	}
	defer resp.Body.Close()

	body, _ := ioutil.ReadAll(resp.Body)
	log.Printf("Ответ GetSnapshotUri: %s", string(body))

	// Упрощенный парсинг
	if uriStart := strings.Index(string(body), "<tt:Uri>"); uriStart > 0 {
		uri := string(body)[uriStart+8:]
		if uriEnd := strings.Index(uri, "</tt:Uri>"); uriEnd > 0 {
			return uri[:uriEnd], nil
		}
	}

	return "", fmt.Errorf("не найден URI снимка")
}

func saveSnapshot(uri, filename string) error {
	// Создаем кастомный HTTP-клиент с поддержкой Digest Auth
	client := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			// Добавляем поддержку Digest Auth
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   30 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
		},
	}

	req, err := http.NewRequest("GET", uri, nil)
	if err != nil {
		return fmt.Errorf("ошибка создания запроса: %v", err)
	}

	// Правильный способ Digest Auth для текущих версий
	transport := &digest.Transport{
		Username: username,
		Password: password,
	}
	client.Transport = transport

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("ошибка запроса: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := ioutil.ReadAll(resp.Body)
		return fmt.Errorf("HTTP ошибка %d: %s", resp.StatusCode, string(body))
	}

	data, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("ошибка чтения: %v", err)
	}

	if len(data) == 0 {
		return fmt.Errorf("получен пустой ответ")
	}

	if !strings.Contains(http.DetectContentType(data), "image") {
		return fmt.Errorf("ответ не является изображением: %s", http.DetectContentType(data))
	}

	if err := ioutil.WriteFile(filename, data, 0644); err != nil {
		return fmt.Errorf("ошибка записи: %v", err)
	}

	return nil
}

func recognize() {
	// 1. Загрузка изображения
	imgPath := "snapshot.jpg"
	img := gocv.IMRead(imgPath, gocv.IMReadColor)
	if img.Empty() {
		log.Fatalf("Не удалось загрузить изображение: %s", imgPath)
	}
	defer img.Close()

	// 2. Предварительная обработка
	processed := preprocessImage(img)
	defer processed.Close()

	// 3. Сохранение обработанного изображения (для отладки)
	tempPath := "processed.jpg"
	gocv.IMWrite(tempPath, processed)

	// 4. Распознавание текста
	number := recognizePlate(tempPath)
	if number == "" {
		log.Println("Номер не распознан")
	} else {
		fmt.Printf("Распознанный номер: %s\n", number)
	}

	// Удаляем временный файл
	os.Remove(tempPath)
}

func preprocessImage(img gocv.Mat) gocv.Mat {
	// Конвертируем в серый
	gray := gocv.NewMat()
	defer gray.Close()
	gocv.CvtColor(img, &gray, gocv.ColorBGRToGray)

	// Улучшаем контраст
	contrast := gocv.NewMat()
	defer contrast.Close()
	gocv.EqualizeHist(gray, &contrast)

	// Бинаризация (пороговая обработка)
	thresh := gocv.NewMat()
	gocv.Threshold(contrast, &thresh, 128, 255, gocv.ThresholdBinaryInv+gocv.ThresholdOtsu)

	return thresh
}

func recognizePlate(imgPath string) string {
	client := gosseract.NewClient()
	defer client.Close()

	// Настройки для русских номеров
	client.SetLanguage("eng+rus")
	client.SetWhitelist("ABEKMHOPCTYXАВЕКМНОРСТУХ0123456789")
	client.SetPageSegMode(gosseract.PSM_SINGLE_LINE)

	// Загружаем изображение
	client.SetImage(imgPath)

	// Получаем текст
	text, err := client.Text()
	if err != nil {
		log.Printf("Ошибка распознавания: %v", err)
		return ""
	}

	// Постобработка результата
	return cleanupNumber(text)
}

func cleanupNumber(text string) string {
	// Удаляем все символы, кроме разрешенных
	var result []rune
	for _, r := range text {
		switch {
		case r >= '0' && r <= '9':
			result = append(result, r)
		case (r >= 'A' && r <= 'Z') || (r >= 'А' && r <= 'Я'):
			result = append(result, r)
		}
	}
	return string(result)
}
