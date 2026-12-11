package service

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"partshelf/internal/domain"
)

type PinoutTemplateInfo struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

var builtinPinouts = map[string]domain.PinoutDefinition{
	"esp32-wroom-32": {
		BoardName: "ESP32-WROOM-32 DevKit",
		Layout:    "dual_header",
		Pins: []domain.PinDefinition{
			{Pin: "3V3", Side: "left", Index: 1, Functions: []string{"POWER"}},
			{Pin: "EN", Side: "left", Index: 2, Functions: []string{"RESET"}},
			{Pin: "GPIO36", Side: "left", Index: 3, Functions: []string{"ADC1_CH0", "RTC_GPIO0", "INPUT_ONLY"}, Warning: "Input only, no internal pullup/pulldown"},
			{Pin: "GPIO39", Side: "left", Index: 4, Functions: []string{"ADC1_CH3", "RTC_GPIO3", "INPUT_ONLY"}, Warning: "Input only, no internal pullup/pulldown"},
			{Pin: "GPIO34", Side: "left", Index: 5, Functions: []string{"ADC1_CH6", "RTC_GPIO4", "INPUT_ONLY"}, Warning: "Input only, no internal pullup/pulldown"},
			{Pin: "GPIO35", Side: "left", Index: 6, Functions: []string{"ADC1_CH7", "RTC_GPIO5", "INPUT_ONLY"}, Warning: "Input only, no internal pullup/pulldown"},
			{Pin: "GPIO32", Side: "left", Index: 7, Functions: []string{"GPIO", "ADC1_CH4", "TOUCH9", "PWM"}},
			{Pin: "GPIO33", Side: "left", Index: 8, Functions: []string{"GPIO", "ADC1_CH5", "TOUCH8", "PWM"}},
			{Pin: "GPIO25", Side: "left", Index: 9, Functions: []string{"GPIO", "DAC1", "ADC2_CH8", "PWM"}},
			{Pin: "GPIO26", Side: "left", Index: 10, Functions: []string{"GPIO", "DAC2", "ADC2_CH9", "PWM"}},
			{Pin: "GPIO27", Side: "left", Index: 11, Functions: []string{"GPIO", "ADC2_CH7", "TOUCH7", "PWM"}},
			{Pin: "GPIO14", Side: "left", Index: 12, Functions: []string{"GPIO", "HSPI_CLK", "ADC2_CH6", "PWM"}},
			{Pin: "GPIO12", Side: "left", Index: 13, Functions: []string{"GPIO", "HSPI_MISO", "ADC2_CH5", "PWM"}, Strapping: true, Warning: "Strapping pin: sets flash voltage (must be LOW at boot)", Pull: "pulldown"},
			{Pin: "GND", Side: "left", Index: 14, Functions: []string{"GND"}},
			{Pin: "GPIO13", Side: "left", Index: 15, Functions: []string{"GPIO", "HSPI_MOSI", "ADC2_CH4", "PWM"}},
			{Pin: "GPIO9", Side: "left", Index: 16, Functions: []string{"FLASH_D2"}, Reserved: true, Warning: "Connected to integrated SPI flash"},
			{Pin: "GPIO10", Side: "left", Index: 17, Functions: []string{"FLASH_D3"}, Reserved: true, Warning: "Connected to integrated SPI flash"},
			{Pin: "GPIO11", Side: "left", Index: 18, Functions: []string{"FLASH_CMD"}, Reserved: true, Warning: "Connected to integrated SPI flash"},
			{Pin: "VIN", Side: "left", Index: 19, Functions: []string{"POWER"}},

			{Pin: "GND", Side: "right", Index: 1, Functions: []string{"GND"}},
			{Pin: "GPIO23", Side: "right", Index: 2, Functions: []string{"GPIO", "VSPI_MOSI", "PWM"}},
			{Pin: "GPIO22", Side: "right", Index: 3, Functions: []string{"GPIO", "I2C_SCL", "PWM"}},
			{Pin: "GPIO1", Side: "right", Index: 4, Functions: []string{"UART0_TX", "GPIO"}, Warning: "Used for USB/UART0 serial console"},
			{Pin: "GPIO3", Side: "right", Index: 5, Functions: []string{"UART0_RX", "GPIO"}, Warning: "Used for USB/UART0 serial console"},
			{Pin: "GPIO21", Side: "right", Index: 6, Functions: []string{"GPIO", "I2C_SDA", "PWM"}},
			{Pin: "GPIO19", Side: "right", Index: 7, Functions: []string{"GPIO", "VSPI_MISO", "PWM"}},
			{Pin: "GPIO18", Side: "right", Index: 8, Functions: []string{"GPIO", "VSPI_CLK", "PWM"}},
			{Pin: "GPIO5", Side: "right", Index: 9, Functions: []string{"GPIO", "VSPI_CS", "PWM"}, Strapping: true, Warning: "Strapping pin (SDIO timing)", Pull: "pullup"},
			{Pin: "GPIO17", Side: "right", Index: 10, Functions: []string{"GPIO", "UART2_TX", "PWM"}},
			{Pin: "GPIO16", Side: "right", Index: 11, Functions: []string{"GPIO", "UART2_RX", "PWM"}},
			{Pin: "GPIO4", Side: "right", Index: 12, Functions: []string{"GPIO", "ADC2_CH0", "TOUCH0", "PWM"}},
			{Pin: "GPIO0", Side: "right", Index: 13, Functions: []string{"GPIO", "ADC2_CH1", "PWM"}, Strapping: true, Warning: "Boot mode strapping pin (LOW enters bootloader)", Pull: "pullup"},
			{Pin: "GPIO2", Side: "right", Index: 14, Functions: []string{"GPIO", "ADC2_CH2", "PWM"}, Strapping: true, Warning: "Strapping pin / onboard LED (must be LOW or floating at boot)"},
			{Pin: "GPIO15", Side: "right", Index: 15, Functions: []string{"GPIO", "HSPI_CS", "ADC2_CH3", "PWM"}, Strapping: true, Warning: "Strapping pin (controls boot log output)", Pull: "pullup"},
			{Pin: "GPIO8", Side: "right", Index: 16, Functions: []string{"FLASH_D1"}, Reserved: true, Warning: "Connected to integrated SPI flash"},
			{Pin: "GPIO7", Side: "right", Index: 17, Functions: []string{"FLASH_D0"}, Reserved: true, Warning: "Connected to integrated SPI flash"},
			{Pin: "GPIO6", Side: "right", Index: 18, Functions: []string{"FLASH_CLK"}, Reserved: true, Warning: "Connected to integrated SPI flash"},
		},
	},
	"esp32-s3": {
		BoardName: "ESP32-S3-DevKitC-1",
		Layout:    "dual_header",
		Pins: []domain.PinDefinition{
			{Pin: "3V3", Side: "left", Index: 1, Functions: []string{"POWER"}},
			{Pin: "RST", Side: "left", Index: 2, Functions: []string{"RESET"}},
			{Pin: "GPIO4", Side: "left", Index: 3, Functions: []string{"GPIO", "ADC1_CH3", "TOUCH4", "PWM"}},
			{Pin: "GPIO5", Side: "left", Index: 4, Functions: []string{"GPIO", "ADC1_CH4", "TOUCH5", "PWM"}},
			{Pin: "GPIO6", Side: "left", Index: 5, Functions: []string{"GPIO", "ADC1_CH5", "TOUCH6", "PWM"}},
			{Pin: "GPIO7", Side: "left", Index: 6, Functions: []string{"GPIO", "ADC1_CH6", "TOUCH7", "PWM"}},
			{Pin: "GPIO15", Side: "left", Index: 7, Functions: []string{"GPIO", "ADC2_CH4", "UART0_RTS", "PWM"}},
			{Pin: "GPIO16", Side: "left", Index: 8, Functions: []string{"GPIO", "ADC2_CH5", "UART0_CTS", "PWM"}},
			{Pin: "GPIO17", Side: "left", Index: 9, Functions: []string{"GPIO", "ADC2_CH6", "UART1_TX", "PWM"}},
			{Pin: "GPIO18", Side: "left", Index: 10, Functions: []string{"GPIO", "ADC2_CH7", "UART1_RX", "PWM"}},
			{Pin: "GPIO8", Side: "left", Index: 11, Functions: []string{"GPIO", "I2C_SDA", "ADC1_CH7", "PWM"}},
			{Pin: "GPIO9", Side: "left", Index: 12, Functions: []string{"GPIO", "I2C_SCL", "ADC1_CH8", "PWM"}},
			{Pin: "GPIO3", Side: "left", Index: 13, Functions: []string{"GPIO", "ADC1_CH2", "PWM"}, Strapping: true, Warning: "JTAG signal source strapping pin"},
			{Pin: "GPIO46", Side: "left", Index: 14, Functions: []string{"GPIO", "INPUT_ONLY"}, Strapping: true, Warning: "Strapping pin (boot mode / ROM log)", Pull: "pulldown"},
			{Pin: "GPIO10", Side: "left", Index: 15, Functions: []string{"GPIO", "SPI_CS", "ADC1_CH9", "PWM"}},
			{Pin: "GPIO11", Side: "left", Index: 16, Functions: []string{"GPIO", "SPI_MOSI", "ADC2_CH0", "PWM"}},
			{Pin: "GPIO12", Side: "left", Index: 17, Functions: []string{"GPIO", "SPI_CLK", "ADC2_CH1", "PWM"}},
			{Pin: "GPIO13", Side: "left", Index: 18, Functions: []string{"GPIO", "SPI_MISO", "ADC2_CH2", "PWM"}},
			{Pin: "GPIO14", Side: "left", Index: 19, Functions: []string{"GPIO", "ADC2_CH3", "PWM"}},

			{Pin: "GND", Side: "right", Index: 1, Functions: []string{"GND"}},
			{Pin: "GPIO43", Side: "right", Index: 2, Functions: []string{"UART0_TX", "GPIO"}},
			{Pin: "GPIO44", Side: "right", Index: 3, Functions: []string{"UART0_RX", "GPIO"}},
			{Pin: "GPIO1", Side: "right", Index: 4, Functions: []string{"GPIO", "ADC1_CH0", "TOUCH1", "PWM"}},
			{Pin: "GPIO2", Side: "right", Index: 5, Functions: []string{"GPIO", "ADC1_CH1", "TOUCH2", "PWM"}},
			{Pin: "GPIO42", Side: "right", Index: 6, Functions: []string{"GPIO", "JTAG_MTMS", "PWM"}},
			{Pin: "GPIO41", Side: "right", Index: 7, Functions: []string{"GPIO", "JTAG_MTDI", "PWM"}},
			{Pin: "GPIO40", Side: "right", Index: 8, Functions: []string{"GPIO", "JTAG_MTDO", "PWM"}},
			{Pin: "GPIO39", Side: "right", Index: 9, Functions: []string{"GPIO", "JTAG_MTCK", "PWM"}},
			{Pin: "GPIO38", Side: "right", Index: 10, Functions: []string{"GPIO", "PWM"}},
			{Pin: "GPIO37", Side: "right", Index: 11, Functions: []string{"GPIO", "PSRAM"}, Reserved: true, Warning: "Reserved on Octal PSRAM (N16R8/N8R8) variants"},
			{Pin: "GPIO36", Side: "right", Index: 12, Functions: []string{"GPIO", "PSRAM"}, Reserved: true, Warning: "Reserved on Octal PSRAM (N16R8/N8R8) variants"},
			{Pin: "GPIO35", Side: "right", Index: 13, Functions: []string{"GPIO", "PSRAM"}, Reserved: true, Warning: "Reserved on Octal PSRAM (N16R8/N8R8) variants"},
			{Pin: "GPIO0", Side: "right", Index: 14, Functions: []string{"GPIO", "RTC_GPIO0", "PWM"}, Strapping: true, Warning: "Boot mode strapping pin (must be HIGH at boot)", Pull: "pullup"},
			{Pin: "GPIO45", Side: "right", Index: 15, Functions: []string{"GPIO"}, Strapping: true, Warning: "VDD_SPI voltage strapping pin (LOW=3.3V, HIGH=1.8V)", Pull: "pulldown"},
			{Pin: "GPIO48", Side: "right", Index: 16, Functions: []string{"GPIO", "RGB_LED", "PWM"}},
			{Pin: "GPIO47", Side: "right", Index: 17, Functions: []string{"GPIO", "PWM"}},
			{Pin: "GPIO21", Side: "right", Index: 18, Functions: []string{"GPIO", "PWM"}},
			{Pin: "GPIO19", Side: "right", Index: 19, Functions: []string{"USB_D-", "GPIO"}, Reserved: true, Warning: "Native USB D-"},
			{Pin: "GPIO20", Side: "right", Index: 20, Functions: []string{"USB_D+", "GPIO"}, Reserved: true, Warning: "Native USB D+"},
		},
	},
	"esp32-c3": {
		BoardName: "ESP32-C3 SuperMini / DevKit",
		Layout:    "dual_header",
		Pins: []domain.PinDefinition{
			{Pin: "GPIO0", Side: "left", Index: 1, Functions: []string{"GPIO", "ADC1_CH0", "PWM"}},
			{Pin: "GPIO1", Side: "left", Index: 2, Functions: []string{"GPIO", "ADC1_CH1", "PWM"}},
			{Pin: "GPIO2", Side: "left", Index: 3, Functions: []string{"GPIO", "ADC1_CH2", "PWM"}, Strapping: true, Warning: "Boot mode strapping pin (must be HIGH at boot)", Pull: "pullup"},
			{Pin: "GPIO3", Side: "left", Index: 4, Functions: []string{"GPIO", "ADC1_CH3", "PWM"}},
			{Pin: "GPIO4", Side: "left", Index: 5, Functions: []string{"GPIO", "ADC1_CH4", "SPI_CS", "PWM"}},
			{Pin: "GPIO5", Side: "left", Index: 6, Functions: []string{"GPIO", "ADC2_CH0", "SPI_MISO", "PWM"}},
			{Pin: "GPIO6", Side: "left", Index: 7, Functions: []string{"GPIO", "SPI_CLK", "PWM"}},
			{Pin: "GPIO7", Side: "left", Index: 8, Functions: []string{"GPIO", "SPI_MOSI", "PWM"}},

			{Pin: "5V", Side: "right", Index: 1, Functions: []string{"POWER"}},
			{Pin: "GND", Side: "right", Index: 2, Functions: []string{"GND"}},
			{Pin: "3V3", Side: "right", Index: 3, Functions: []string{"POWER"}},
			{Pin: "GPIO8", Side: "right", Index: 4, Functions: []string{"GPIO", "I2C_SDA", "LED", "PWM"}, Strapping: true, Warning: "Strapping pin (must be HIGH for SPI boot)", Pull: "pullup"},
			{Pin: "GPIO9", Side: "right", Index: 5, Functions: []string{"GPIO", "I2C_SCL", "BOOT", "PWM"}, Strapping: true, Warning: "Boot mode strapping pin (LOW enters download mode)", Pull: "pullup"},
			{Pin: "GPIO10", Side: "right", Index: 6, Functions: []string{"GPIO", "PWM"}},
			{Pin: "GPIO20", Side: "right", Index: 7, Functions: []string{"UART0_RX", "GPIO"}},
			{Pin: "GPIO21", Side: "right", Index: 8, Functions: []string{"UART0_TX", "GPIO"}},
		},
	},
	"esp8266-nodemcu": {
		BoardName: "ESP8266 NodeMCU v2/v3",
		Layout:    "dual_header",
		Pins: []domain.PinDefinition{
			{Pin: "A0", Side: "left", Index: 1, Functions: []string{"ADC0", "INPUT_ONLY"}},
			{Pin: "GND", Side: "left", Index: 2, Functions: []string{"GND"}},
			{Pin: "VU", Side: "left", Index: 3, Functions: []string{"POWER"}},
			{Pin: "GPIO10", Side: "left", Index: 4, Functions: []string{"SD3", "GPIO"}, Reserved: true, Warning: "Connected to flash on most boards"},
			{Pin: "GPIO9", Side: "left", Index: 5, Functions: []string{"SD2", "GPIO"}, Reserved: true, Warning: "Connected to flash on most boards"},
			{Pin: "3V3", Side: "left", Index: 6, Functions: []string{"POWER"}},
			{Pin: "EN", Side: "left", Index: 7, Functions: []string{"RESET"}},
			{Pin: "RST", Side: "left", Index: 8, Functions: []string{"RESET"}},

			{Pin: "GPIO16 (D0)", Side: "right", Index: 1, Functions: []string{"GPIO", "WAKE"}, Warning: "No I2C/PWM/interrupt support; tied to deep-sleep wake"},
			{Pin: "GPIO5 (D1)", Side: "right", Index: 2, Functions: []string{"GPIO", "I2C_SCL", "PWM"}},
			{Pin: "GPIO4 (D2)", Side: "right", Index: 3, Functions: []string{"GPIO", "I2C_SDA", "PWM"}},
			{Pin: "GPIO0 (D3)", Side: "right", Index: 4, Functions: []string{"GPIO", "PWM"}, Strapping: true, Warning: "Boot mode strapping pin (LOW enters flash mode)", Pull: "pullup"},
			{Pin: "GPIO2 (D4)", Side: "right", Index: 5, Functions: []string{"GPIO", "UART1_TX", "PWM"}, Strapping: true, Warning: "Must be HIGH at boot; onboard LED"},
			{Pin: "GPIO14 (D5)", Side: "right", Index: 6, Functions: []string{"GPIO", "SPI_CLK", "PWM"}},
			{Pin: "GPIO12 (D6)", Side: "right", Index: 7, Functions: []string{"GPIO", "SPI_MISO", "PWM"}},
			{Pin: "GPIO13 (D7)", Side: "right", Index: 8, Functions: []string{"GPIO", "SPI_MOSI", "PWM"}},
			{Pin: "GPIO15 (D8)", Side: "right", Index: 9, Functions: []string{"GPIO", "SPI_CS", "PWM"}, Strapping: true, Warning: "Must be LOW at boot", Pull: "pulldown"},
			{Pin: "GPIO3 (RX)", Side: "right", Index: 10, Functions: []string{"UART0_RX", "GPIO"}},
			{Pin: "GPIO1 (TX)", Side: "right", Index: 11, Functions: []string{"UART0_TX", "GPIO"}},
		},
	},
	"rp2040": {
		BoardName: "Raspberry Pi Pico (RP2040)",
		Layout:    "dual_header",
		Pins: []domain.PinDefinition{
			{Pin: "GP0", Side: "left", Index: 1, Functions: []string{"GPIO", "UART0_TX", "I2C0_SDA", "SPI0_RX", "PWM"}},
			{Pin: "GP1", Side: "left", Index: 2, Functions: []string{"GPIO", "UART0_RX", "I2C0_SCL", "SPI0_CS", "PWM"}},
			{Pin: "GND", Side: "left", Index: 3, Functions: []string{"GND"}},
			{Pin: "GP2", Side: "left", Index: 4, Functions: []string{"GPIO", "I2C1_SDA", "SPI0_SCK", "PWM"}},
			{Pin: "GP3", Side: "left", Index: 5, Functions: []string{"GPIO", "I2C1_SCL", "SPI0_TX", "PWM"}},
			{Pin: "GP4", Side: "left", Index: 6, Functions: []string{"GPIO", "UART1_TX", "I2C0_SDA", "SPI0_RX", "PWM"}},
			{Pin: "GP5", Side: "left", Index: 7, Functions: []string{"GPIO", "UART1_RX", "I2C0_SCL", "SPI0_CS", "PWM"}},
			{Pin: "GP6", Side: "left", Index: 8, Functions: []string{"GPIO", "I2C1_SDA", "SPI0_SCK", "PWM"}},
			{Pin: "GP7", Side: "left", Index: 9, Functions: []string{"GPIO", "I2C1_SCL", "SPI0_TX", "PWM"}},
			{Pin: "GP8", Side: "left", Index: 10, Functions: []string{"GPIO", "UART1_TX", "I2C0_SDA", "SPI1_RX", "PWM"}},
			{Pin: "GP9", Side: "left", Index: 11, Functions: []string{"GPIO", "UART1_RX", "I2C0_SCL", "SPI1_CS", "PWM"}},
			{Pin: "GP10", Side: "left", Index: 12, Functions: []string{"GPIO", "I2C1_SDA", "SPI1_SCK", "PWM"}},
			{Pin: "GP11", Side: "left", Index: 13, Functions: []string{"GPIO", "I2C1_SCL", "SPI1_TX", "PWM"}},
			{Pin: "GP12", Side: "left", Index: 14, Functions: []string{"GPIO", "UART0_TX", "I2C0_SDA", "SPI1_RX", "PWM"}},
			{Pin: "GP13", Side: "left", Index: 15, Functions: []string{"GPIO", "UART0_RX", "I2C0_SCL", "SPI1_CS", "PWM"}},
			{Pin: "GP14", Side: "left", Index: 16, Functions: []string{"GPIO", "I2C1_SDA", "SPI1_SCK", "PWM"}},
			{Pin: "GP15", Side: "left", Index: 17, Functions: []string{"GPIO", "I2C1_SCL", "SPI1_TX", "PWM"}},

			{Pin: "VBUS", Side: "right", Index: 1, Functions: []string{"POWER"}},
			{Pin: "VSYS", Side: "right", Index: 2, Functions: []string{"POWER"}},
			{Pin: "3V3", Side: "right", Index: 3, Functions: []string{"POWER"}},
			{Pin: "ADC_VREF", Side: "right", Index: 4, Functions: []string{"ADC"}},
			{Pin: "GP28", Side: "right", Index: 5, Functions: []string{"GPIO", "ADC2", "PWM"}},
			{Pin: "GP27", Side: "right", Index: 6, Functions: []string{"GPIO", "ADC1", "I2C1_SCL", "PWM"}},
			{Pin: "GP26", Side: "right", Index: 7, Functions: []string{"GPIO", "ADC0", "I2C1_SDA", "PWM"}},
			{Pin: "RUN", Side: "right", Index: 8, Functions: []string{"RESET"}},
			{Pin: "GP22", Side: "right", Index: 9, Functions: []string{"GPIO", "PWM"}},
			{Pin: "GP21", Side: "right", Index: 10, Functions: []string{"GPIO", "I2C0_SCL", "PWM"}},
			{Pin: "GP20", Side: "right", Index: 11, Functions: []string{"GPIO", "I2C0_SDA", "PWM"}},
			{Pin: "GP19", Side: "right", Index: 12, Functions: []string{"GPIO", "SPI0_TX", "I2C1_SCL", "PWM"}},
			{Pin: "GP18", Side: "right", Index: 13, Functions: []string{"GPIO", "SPI0_SCK", "I2C1_SDA", "PWM"}},
			{Pin: "GP17", Side: "right", Index: 14, Functions: []string{"GPIO", "UART0_RX", "SPI0_CS", "I2C0_SCL", "PWM"}},
			{Pin: "GP16", Side: "right", Index: 15, Functions: []string{"GPIO", "UART0_TX", "SPI0_RX", "I2C0_SDA", "PWM"}},
		},
	},
	"esp32-c6": {
		BoardName: "ESP32-C6-DevKitC-1 (WiFi 6 / Zigbee)",
		Layout:    "dual_header",
		Pins: []domain.PinDefinition{
			{Pin: "3V3", Side: "left", Index: 1, Functions: []string{"POWER"}},
			{Pin: "RST", Side: "left", Index: 2, Functions: []string{"RESET"}},
			{Pin: "GPIO0", Side: "left", Index: 3, Functions: []string{"GPIO", "ADC1_CH0", "LP_GPIO0", "PWM"}},
			{Pin: "GPIO1", Side: "left", Index: 4, Functions: []string{"GPIO", "ADC1_CH1", "LP_GPIO1", "PWM"}},
			{Pin: "GPIO2", Side: "left", Index: 5, Functions: []string{"GPIO", "ADC1_CH2", "LP_GPIO2", "PWM"}},
			{Pin: "GPIO3", Side: "left", Index: 6, Functions: []string{"GPIO", "ADC1_CH3", "LP_GPIO3", "PWM"}},
			{Pin: "GPIO4", Side: "left", Index: 7, Functions: []string{"GPIO", "ADC1_CH4", "SPI_MOSI", "PWM"}},
			{Pin: "GPIO5", Side: "left", Index: 8, Functions: []string{"GPIO", "ADC1_CH5", "SPI_MISO", "PWM"}},
			{Pin: "GPIO6", Side: "left", Index: 9, Functions: []string{"GPIO", "ADC1_CH6", "SPI_CLK", "I2C_SDA", "PWM"}},
			{Pin: "GPIO7", Side: "left", Index: 10, Functions: []string{"GPIO", "SPI_CS", "I2C_SCL", "PWM"}},
			{Pin: "GPIO8", Side: "left", Index: 11, Functions: []string{"GPIO", "RGB_LED", "PWM"}, Strapping: true, Warning: "Strapping pin (ROM boot log / SPI boot)", Pull: "pullup"},
			{Pin: "GPIO9", Side: "left", Index: 12, Functions: []string{"GPIO", "BOOT", "PWM"}, Strapping: true, Warning: "Boot mode strapping pin (LOW enters download mode)", Pull: "pullup"},

			{Pin: "5V", Side: "right", Index: 1, Functions: []string{"POWER"}},
			{Pin: "GND", Side: "right", Index: 2, Functions: []string{"GND"}},
			{Pin: "GPIO16", Side: "right", Index: 3, Functions: []string{"UART0_TX", "GPIO"}},
			{Pin: "GPIO17", Side: "right", Index: 4, Functions: []string{"UART0_RX", "GPIO"}},
			{Pin: "GPIO15", Side: "right", Index: 5, Functions: []string{"GPIO", "PWM"}, Strapping: true, Warning: "JTAG signal source strapping pin"},
			{Pin: "GPIO14", Side: "right", Index: 6, Functions: []string{"GPIO", "PWM"}},
			{Pin: "GPIO13", Side: "right", Index: 7, Functions: []string{"USB_D+", "GPIO"}, Reserved: true, Warning: "Native USB JTAG/Serial D+"},
			{Pin: "GPIO12", Side: "right", Index: 8, Functions: []string{"USB_D-", "GPIO"}, Reserved: true, Warning: "Native USB JTAG/Serial D-"},
			{Pin: "GPIO18", Side: "right", Index: 9, Functions: []string{"GPIO", "SDIO", "PWM"}},
			{Pin: "GPIO19", Side: "right", Index: 10, Functions: []string{"GPIO", "SDIO", "PWM"}},
			{Pin: "GPIO20", Side: "right", Index: 11, Functions: []string{"GPIO", "PWM"}},
			{Pin: "GPIO21", Side: "right", Index: 12, Functions: []string{"GPIO", "PWM"}},
			{Pin: "GPIO22", Side: "right", Index: 13, Functions: []string{"GPIO", "PWM"}},
			{Pin: "GPIO23", Side: "right", Index: 14, Functions: []string{"GPIO", "PWM"}},
		},
	},
	"esp32-s2-mini": {
		BoardName: "Wemos S2 Mini (ESP32-S2)",
		Layout:    "dual_header",
		Pins: []domain.PinDefinition{
			{Pin: "RST", Side: "left", Index: 1, Functions: []string{"RESET"}},
			{Pin: "GPIO3", Side: "left", Index: 2, Functions: []string{"GPIO", "ADC1_CH2", "PWM"}},
			{Pin: "GPIO5", Side: "left", Index: 3, Functions: []string{"GPIO", "ADC1_CH4", "PWM"}},
			{Pin: "GPIO7", Side: "left", Index: 4, Functions: []string{"GPIO", "ADC1_CH6", "SPI_MISO", "PWM"}},
			{Pin: "GPIO9", Side: "left", Index: 5, Functions: []string{"GPIO", "ADC1_CH8", "SPI_MOSI", "PWM"}},
			{Pin: "GPIO11", Side: "left", Index: 6, Functions: []string{"GPIO", "ADC2_CH0", "SPI_CS", "PWM"}},
			{Pin: "GPIO12", Side: "left", Index: 7, Functions: []string{"GPIO", "ADC2_CH1", "SPI_CLK", "PWM"}},
			{Pin: "GPIO15", Side: "left", Index: 8, Functions: []string{"GPIO", "ADC2_CH4", "LED", "PWM"}},
			{Pin: "GPIO16", Side: "left", Index: 9, Functions: []string{"GPIO", "ADC2_CH5", "PWM"}},
			{Pin: "GPIO18", Side: "left", Index: 10, Functions: []string{"GPIO", "DAC2", "ADC2_CH7", "PWM"}},
			{Pin: "GPIO33", Side: "left", Index: 11, Functions: []string{"GPIO", "I2C_SDA", "PWM"}},
			{Pin: "GPIO35", Side: "left", Index: 12, Functions: []string{"GPIO", "I2C_SCL", "PWM"}},
			{Pin: "GPIO37", Side: "left", Index: 13, Functions: []string{"GPIO", "UART0_TX", "PWM"}},
			{Pin: "GPIO39", Side: "left", Index: 14, Functions: []string{"GPIO", "UART0_RX", "PWM"}},

			{Pin: "VBUS", Side: "right", Index: 1, Functions: []string{"POWER"}},
			{Pin: "GND", Side: "right", Index: 2, Functions: []string{"GND"}},
			{Pin: "3V3", Side: "right", Index: 3, Functions: []string{"POWER"}},
			{Pin: "GPIO1", Side: "right", Index: 4, Functions: []string{"GPIO", "ADC1_CH0", "PWM"}},
			{Pin: "GPIO2", Side: "right", Index: 5, Functions: []string{"GPIO", "ADC1_CH1", "PWM"}},
			{Pin: "GPIO4", Side: "right", Index: 6, Functions: []string{"GPIO", "ADC1_CH3", "PWM"}},
			{Pin: "GPIO6", Side: "right", Index: 7, Functions: []string{"GPIO", "ADC1_CH5", "PWM"}},
			{Pin: "GPIO8", Side: "right", Index: 8, Functions: []string{"GPIO", "ADC1_CH7", "PWM"}},
			{Pin: "GPIO10", Side: "right", Index: 9, Functions: []string{"GPIO", "ADC1_CH9", "PWM"}},
			{Pin: "GPIO13", Side: "right", Index: 10, Functions: []string{"GPIO", "ADC2_CH2", "PWM"}},
			{Pin: "GPIO14", Side: "right", Index: 11, Functions: []string{"GPIO", "ADC2_CH3", "PWM"}},
			{Pin: "GPIO17", Side: "right", Index: 12, Functions: []string{"GPIO", "DAC1", "ADC2_CH6", "PWM"}},
			{Pin: "GPIO21", Side: "right", Index: 13, Functions: []string{"GPIO", "PWM"}},
			{Pin: "GPIO0", Side: "right", Index: 14, Functions: []string{"GPIO", "BOOT", "PWM"}, Strapping: true, Warning: "Boot mode strapping pin (LOW enters DFU)", Pull: "pullup"},
		},
	},
	"wemos-d1-mini": {
		BoardName: "Wemos D1 Mini (ESP8266)",
		Layout:    "dual_header",
		Pins: []domain.PinDefinition{
			{Pin: "RST", Side: "left", Index: 1, Functions: []string{"RESET"}},
			{Pin: "A0", Side: "left", Index: 2, Functions: []string{"ADC0", "INPUT_ONLY"}},
			{Pin: "D0 (GPIO16)", Side: "left", Index: 3, Functions: []string{"GPIO", "WAKE"}, Warning: "No I2C/PWM/interrupt support"},
			{Pin: "D5 (GPIO14)", Side: "left", Index: 4, Functions: []string{"GPIO", "SPI_CLK", "PWM"}},
			{Pin: "D6 (GPIO12)", Side: "left", Index: 5, Functions: []string{"GPIO", "SPI_MISO", "PWM"}},
			{Pin: "D7 (GPIO13)", Side: "left", Index: 6, Functions: []string{"GPIO", "SPI_MOSI", "PWM"}},
			{Pin: "D8 (GPIO15)", Side: "left", Index: 7, Functions: []string{"GPIO", "SPI_CS", "PWM"}, Strapping: true, Warning: "Must be LOW at boot", Pull: "pulldown"},
			{Pin: "3V3", Side: "left", Index: 8, Functions: []string{"POWER"}},

			{Pin: "TX (GPIO1)", Side: "right", Index: 1, Functions: []string{"UART0_TX", "GPIO"}},
			{Pin: "RX (GPIO3)", Side: "right", Index: 2, Functions: []string{"UART0_RX", "GPIO"}},
			{Pin: "D1 (GPIO5)", Side: "right", Index: 3, Functions: []string{"GPIO", "I2C_SCL", "PWM"}},
			{Pin: "D2 (GPIO4)", Side: "right", Index: 4, Functions: []string{"GPIO", "I2C_SDA", "PWM"}},
			{Pin: "D3 (GPIO0)", Side: "right", Index: 5, Functions: []string{"GPIO", "PWM"}, Strapping: true, Warning: "Boot mode strapping pin (LOW enters flash mode)", Pull: "pullup"},
			{Pin: "D4 (GPIO2)", Side: "right", Index: 6, Functions: []string{"GPIO", "UART1_TX", "LED", "PWM"}, Strapping: true, Warning: "Must be HIGH at boot; onboard LED"},
			{Pin: "GND", Side: "right", Index: 7, Functions: []string{"GND"}},
			{Pin: "5V", Side: "right", Index: 8, Functions: []string{"POWER"}},
		},
	},
	"xiao-esp32c3": {
		BoardName: "Seeed XIAO ESP32-C3",
		Layout:    "dual_header",
		Pins: []domain.PinDefinition{
			{Pin: "D0 (GPIO2)", Side: "left", Index: 1, Functions: []string{"GPIO", "ADC1_CH2", "PWM"}, Strapping: true, Warning: "Boot mode strapping pin (must be HIGH at boot)", Pull: "pullup"},
			{Pin: "D1 (GPIO3)", Side: "left", Index: 2, Functions: []string{"GPIO", "ADC1_CH3", "PWM"}},
			{Pin: "D2 (GPIO4)", Side: "left", Index: 3, Functions: []string{"GPIO", "ADC1_CH4", "PWM"}},
			{Pin: "D3 (GPIO5)", Side: "left", Index: 4, Functions: []string{"GPIO", "ADC2_CH0", "PWM"}},
			{Pin: "D4 (GPIO6)", Side: "left", Index: 5, Functions: []string{"GPIO", "I2C_SDA", "PWM"}},
			{Pin: "D5 (GPIO7)", Side: "left", Index: 6, Functions: []string{"GPIO", "I2C_SCL", "PWM"}},
			{Pin: "D6 (GPIO21)", Side: "left", Index: 7, Functions: []string{"UART0_TX", "GPIO"}},

			{Pin: "5V", Side: "right", Index: 1, Functions: []string{"POWER"}},
			{Pin: "GND", Side: "right", Index: 2, Functions: []string{"GND"}},
			{Pin: "3V3", Side: "right", Index: 3, Functions: []string{"POWER"}},
			{Pin: "D10 (GPIO10)", Side: "right", Index: 4, Functions: []string{"GPIO", "SPI_MOSI", "PWM"}},
			{Pin: "D9 (GPIO9)", Side: "right", Index: 5, Functions: []string{"GPIO", "SPI_MISO", "BOOT", "PWM"}, Strapping: true, Warning: "Boot mode strapping pin (LOW enters download mode)", Pull: "pullup"},
			{Pin: "D8 (GPIO8)", Side: "right", Index: 6, Functions: []string{"GPIO", "SPI_CLK", "PWM"}, Strapping: true, Warning: "Strapping pin", Pull: "pullup"},
			{Pin: "D7 (GPIO20)", Side: "right", Index: 7, Functions: []string{"UART0_RX", "GPIO"}},
		},
	},
	"arduino-nano": {
		BoardName: "Arduino Nano (ATmega328P)",
		Layout:    "dual_header",
		Pins: []domain.PinDefinition{
			{Pin: "D12", Side: "left", Index: 1, Functions: []string{"GPIO", "SPI_MISO"}},
			{Pin: "D11", Side: "left", Index: 2, Functions: []string{"GPIO", "SPI_MOSI", "PWM"}},
			{Pin: "D10", Side: "left", Index: 3, Functions: []string{"GPIO", "SPI_CS", "PWM"}},
			{Pin: "D9", Side: "left", Index: 4, Functions: []string{"GPIO", "PWM"}},
			{Pin: "D8", Side: "left", Index: 5, Functions: []string{"GPIO"}},
			{Pin: "D7", Side: "left", Index: 6, Functions: []string{"GPIO"}},
			{Pin: "D6", Side: "left", Index: 7, Functions: []string{"GPIO", "PWM"}},
			{Pin: "D5", Side: "left", Index: 8, Functions: []string{"GPIO", "PWM"}},
			{Pin: "D4", Side: "left", Index: 9, Functions: []string{"GPIO"}},
			{Pin: "D3", Side: "left", Index: 10, Functions: []string{"GPIO", "INT1", "PWM"}},
			{Pin: "D2", Side: "left", Index: 11, Functions: []string{"GPIO", "INT0"}},
			{Pin: "GND", Side: "left", Index: 12, Functions: []string{"GND"}},
			{Pin: "RST", Side: "left", Index: 13, Functions: []string{"RESET"}},
			{Pin: "RX0 (D0)", Side: "left", Index: 14, Functions: []string{"UART0_RX", "GPIO"}, Warning: "Connected to USB-Serial"},
			{Pin: "TX1 (D1)", Side: "left", Index: 15, Functions: []string{"UART0_TX", "GPIO"}, Warning: "Connected to USB-Serial"},

			{Pin: "D13", Side: "right", Index: 1, Functions: []string{"GPIO", "SPI_SCK", "LED"}},
			{Pin: "3V3", Side: "right", Index: 2, Functions: []string{"POWER"}},
			{Pin: "AREF", Side: "right", Index: 3, Functions: []string{"ADC"}},
			{Pin: "A0", Side: "right", Index: 4, Functions: []string{"ADC0", "GPIO"}},
			{Pin: "A1", Side: "right", Index: 5, Functions: []string{"ADC1", "GPIO"}},
			{Pin: "A2", Side: "right", Index: 6, Functions: []string{"ADC2", "GPIO"}},
			{Pin: "A3", Side: "right", Index: 7, Functions: []string{"ADC3", "GPIO"}},
			{Pin: "A4", Side: "right", Index: 8, Functions: []string{"ADC4", "I2C_SDA", "GPIO"}},
			{Pin: "A5", Side: "right", Index: 9, Functions: []string{"ADC5", "I2C_SCL", "GPIO"}},
			{Pin: "A6", Side: "right", Index: 10, Functions: []string{"ADC6", "INPUT_ONLY"}},
			{Pin: "A7", Side: "right", Index: 11, Functions: []string{"ADC7", "INPUT_ONLY"}},
			{Pin: "5V", Side: "right", Index: 12, Functions: []string{"POWER"}},
			{Pin: "RST", Side: "right", Index: 13, Functions: []string{"RESET"}},
			{Pin: "GND", Side: "right", Index: 14, Functions: []string{"GND"}},
			{Pin: "VIN", Side: "right", Index: 15, Functions: []string{"POWER"}},
		},
	},
	"stm32-bluepill": {
		BoardName: "STM32F103C8T6 Blue Pill",
		Layout:    "dual_header",
		Pins: []domain.PinDefinition{
			{Pin: "PB12", Side: "left", Index: 1, Functions: []string{"GPIO", "SPI2_NSS"}},
			{Pin: "PB13", Side: "left", Index: 2, Functions: []string{"GPIO", "SPI2_SCK"}},
			{Pin: "PB14", Side: "left", Index: 3, Functions: []string{"GPIO", "SPI2_MISO"}},
			{Pin: "PB15", Side: "left", Index: 4, Functions: []string{"GPIO", "SPI2_MOSI"}},
			{Pin: "PA8", Side: "left", Index: 5, Functions: []string{"GPIO", "PWM"}},
			{Pin: "PA9", Side: "left", Index: 6, Functions: []string{"GPIO", "UART1_TX", "PWM"}},
			{Pin: "PA10", Side: "left", Index: 7, Functions: []string{"GPIO", "UART1_RX", "PWM"}},
			{Pin: "PA11", Side: "left", Index: 8, Functions: []string{"USB_D-", "CAN_RX", "GPIO"}, Reserved: true, Warning: "Native USB D-"},
			{Pin: "PA12", Side: "left", Index: 9, Functions: []string{"USB_D+", "CAN_TX", "GPIO"}, Reserved: true, Warning: "Native USB D+"},
			{Pin: "PA15", Side: "left", Index: 10, Functions: []string{"GPIO", "SPI1_NSS"}},
			{Pin: "PB3", Side: "left", Index: 11, Functions: []string{"GPIO", "SPI1_SCK"}},
			{Pin: "PB4", Side: "left", Index: 12, Functions: []string{"GPIO", "SPI1_MISO"}},
			{Pin: "PB5", Side: "left", Index: 13, Functions: []string{"GPIO", "SPI1_MOSI"}},
			{Pin: "PB6", Side: "left", Index: 14, Functions: []string{"GPIO", "I2C1_SCL", "PWM"}},
			{Pin: "PB7", Side: "left", Index: 15, Functions: []string{"GPIO", "I2C1_SDA", "PWM"}},
			{Pin: "PB8", Side: "left", Index: 16, Functions: []string{"GPIO", "I2C1_SCL", "CAN_RX", "PWM"}},
			{Pin: "PB9", Side: "left", Index: 17, Functions: []string{"GPIO", "I2C1_SDA", "CAN_TX", "PWM"}},
			{Pin: "5V", Side: "left", Index: 18, Functions: []string{"POWER"}},
			{Pin: "GND", Side: "left", Index: 19, Functions: []string{"GND"}},
			{Pin: "3V3", Side: "left", Index: 20, Functions: []string{"POWER"}},

			{Pin: "PC13", Side: "right", Index: 1, Functions: []string{"GPIO", "LED"}},
			{Pin: "PA0", Side: "right", Index: 2, Functions: []string{"GPIO", "ADC0", "UART2_CTS", "PWM"}},
			{Pin: "PA1", Side: "right", Index: 3, Functions: []string{"GPIO", "ADC1", "UART2_RTS", "PWM"}},
			{Pin: "PA2", Side: "right", Index: 4, Functions: []string{"GPIO", "ADC2", "UART2_TX", "PWM"}},
			{Pin: "PA3", Side: "right", Index: 5, Functions: []string{"GPIO", "ADC3", "UART2_RX", "PWM"}},
			{Pin: "PA4", Side: "right", Index: 6, Functions: []string{"GPIO", "ADC4", "SPI1_NSS"}},
			{Pin: "PA5", Side: "right", Index: 7, Functions: []string{"GPIO", "ADC5", "SPI1_SCK"}},
			{Pin: "PA6", Side: "right", Index: 8, Functions: []string{"GPIO", "ADC6", "SPI1_MISO", "PWM"}},
			{Pin: "PA7", Side: "right", Index: 9, Functions: []string{"GPIO", "ADC7", "SPI1_MOSI", "PWM"}},
			{Pin: "PB0", Side: "right", Index: 10, Functions: []string{"GPIO", "ADC8", "PWM"}},
			{Pin: "PB1", Side: "right", Index: 11, Functions: []string{"GPIO", "ADC9", "PWM"}},
			{Pin: "PB10", Side: "right", Index: 12, Functions: []string{"GPIO", "I2C2_SCL", "UART3_TX"}},
			{Pin: "PB11", Side: "right", Index: 13, Functions: []string{"GPIO", "I2C2_SDA", "UART3_RX"}},
			{Pin: "NRST", Side: "right", Index: 14, Functions: []string{"RESET"}},
			{Pin: "3V3", Side: "right", Index: 15, Functions: []string{"POWER"}},
			{Pin: "GND", Side: "right", Index: 16, Functions: []string{"GND"}},
		},
	},
}

func ListPinoutTemplates() []PinoutTemplateInfo {
	var out []PinoutTemplateInfo
	for k, v := range builtinPinouts {
		out = append(out, PinoutTemplateInfo{Key: k, Name: v.BoardName})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}

func GetPinoutTemplateJSON(key string) (string, error) {
	def, ok := builtinPinouts[strings.ToLower(strings.TrimSpace(key))]
	if !ok {
		return "", fmt.Errorf("%w: unknown pinout template %q", domain.ErrNotFound, key)
	}
	b, err := json.MarshalIndent(def, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func ValidatePinoutJSON(raw string) (*domain.PinoutDefinition, error) {
	var def domain.PinoutDefinition
	if err := json.Unmarshal([]byte(raw), &def); err != nil {
		return nil, fmt.Errorf("%w: invalid pinout JSON: %v", domain.ErrInvalid, err)
	}
	if strings.TrimSpace(def.BoardName) == "" {
		return nil, fmt.Errorf("%w: board_name is required in pinout JSON", domain.ErrInvalid)
	}
	if len(def.Pins) == 0 {
		return nil, fmt.Errorf("%w: pins array must not be empty", domain.ErrInvalid)
	}
	return &def, nil
}

// CheckProjectPinConflicts inspects a project's BOM pin mappings against board pinout definitions.
func CheckProjectPinConflicts(items []domain.ProjectItem) []domain.PinConflict {
	var conflicts []domain.PinConflict
	for _, pi := range items {
		if pi.Status == "returned" || strings.TrimSpace(pi.PinMapJSON) == "" || strings.TrimSpace(pi.PinMapJSON) == "{}" {
			continue
		}
		var pinMap map[string]string
		if err := json.Unmarshal([]byte(pi.PinMapJSON), &pinMap); err != nil {
			continue
		}
		var def *domain.PinoutDefinition
		if pi.PinoutJSON != nil && strings.TrimSpace(*pi.PinoutJSON) != "" {
			var parsed domain.PinoutDefinition
			if err := json.Unmarshal([]byte(*pi.PinoutJSON), &parsed); err == nil {
				def = &parsed
			}
		}
		if def == nil {
			continue
		}

		pinLookup := make(map[string]domain.PinDefinition, len(def.Pins))
		for _, p := range def.Pins {
			pinLookup[strings.ToUpper(strings.TrimSpace(p.Pin))] = p
		}

		for pinName, target := range pinMap {
			p, ok := pinLookup[strings.ToUpper(strings.TrimSpace(pinName))]
			if !ok {
				continue
			}
			if p.Reserved {
				msg := p.Warning
				if msg == "" {
					msg = "Pin is reserved for flash/PSRAM/USB"
				}
				conflicts = append(conflicts, domain.PinConflict{
					Pin:      pinName,
					Severity: "error",
					Message:  msg,
					Target:   fmt.Sprintf("%s -> %s", pi.ItemName, target),
				})
			} else if p.Strapping || p.Warning != "" {
				msg := p.Warning
				if msg == "" {
					msg = "Strapping pin"
				}
				conflicts = append(conflicts, domain.PinConflict{
					Pin:      pinName,
					Severity: "warning",
					Message:  msg,
					Target:   fmt.Sprintf("%s -> %s", pi.ItemName, target),
				})
			}
		}
	}
	return conflicts
}
