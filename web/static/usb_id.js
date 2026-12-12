// Read-only Web Serial USB device identification (ESPConnect-style, no flashing)
window.PartShelfUSB = {
  usbMap: {
    "303a:1001": { bridge: "Espressif Native USB JTAG/Serial", chip: "ESP32-S3 / C3 / C6 / H2" },
    "303a:0002": { bridge: "Espressif ESP32-S2 USB", chip: "ESP32-S2" },
    "10c4:ea60": { bridge: "Silicon Labs CP2102/CP2104", chip: "ESP32 / ESP8266" },
    "1a86:7523": { bridge: "WCH CH340", chip: "ESP32 / ESP8266 / Arduino" },
    "1a86:55d4": { bridge: "WCH CH9102", chip: "ESP32-S3 / C3" },
    "1a86:55d3": { bridge: "WCH CH343", chip: "ESP32-S3 / C3" },
    "0403:6001": { bridge: "FTDI FT232R", chip: "UART Bridge" },
    "2e8a:0005": { bridge: "Raspberry Pi MicroPython", chip: "RP2040 / RP2350" },
    "2e8a:000a": { bridge: "Raspberry Pi Pico", chip: "RP2040" },
    "2341:0043": { bridge: "Arduino Uno", chip: "ATmega328P" },
    "2341:8036": { bridge: "Arduino Leonardo / Pro Micro", chip: "ATmega32U4" },
    "1b4f:9206": { bridge: "SparkFun Pro Micro", chip: "ATmega32U4" },
    "16c0:0483": { bridge: "PJRC Teensy", chip: "Teensy" }
  },

  async identify() {
    if (!("serial" in navigator)) {
      throw new Error("Web Serial API is not supported in this browser (use Chrome/Edge over HTTPS or localhost).");
    }
    const port = await navigator.serial.requestPort();
    const info = port.getInfo();
    const vid = info.usbVendorId ? info.usbVendorId.toString(16).padStart(4, "0") : "";
    const pid = info.usbProductId ? info.usbProductId.toString(16).padStart(4, "0") : "";
    const key = vid && pid ? `${vid}:${pid}` : "";
    const match = this.usbMap[key] || { bridge: key ? `USB ${key}` : "Unknown Serial", chip: "" };

    let bootLog = "";
    let mac = "";
    let chipGuess = match.chip;

    try {
      await port.open({ baudRate: 115200 });
      // Pulse RTS to reset into normal boot and capture startup banner
      try {
        await port.setSignals({ dataTerminalReady: false, requestToSend: true });
        await new Promise(r => setTimeout(r, 100));
        await port.setSignals({ dataTerminalReady: false, requestToSend: false });
      } catch (_) {}

      const reader = port.readable.getReader();
      const decoder = new TextDecoder();
      const deadline = Date.now() + 1200;
      try {
        while (Date.now() < deadline) {
          const timeout = new Promise(r => setTimeout(() => r({ done: true }), 250));
          const res = await Promise.race([reader.read(), timeout]);
          if (res.done || !res.value) break;
          bootLog += decoder.decode(res.value, { stream: true });
          if (bootLog.length > 1500) break;
        }
      } finally {
        reader.releaseLock();
      }
    } catch (_) {
      // Port may already be busy; USB VID/PID info is still useful
    } finally {
      try { await port.close(); } catch (_) {}
    }

    const macMatch = bootLog.match(/([0-9a-fA-F]{2}(?::[0-9a-fA-F]{2}){5})/);
    if (macMatch) mac = macMatch[1].toUpperCase();

    if (/ESP32-S3/i.test(bootLog)) chipGuess = "ESP32-S3";
    else if (/ESP32-C3/i.test(bootLog)) chipGuess = "ESP32-C3";
    else if (/ESP32-C6/i.test(bootLog)) chipGuess = "ESP32-C6";
    else if (/ESP32-S2/i.test(bootLog)) chipGuess = "ESP32-S2";
    else if (/ESP32/i.test(bootLog)) chipGuess = "ESP32";
    else if (/ESP8266/i.test(bootLog)) chipGuess = "ESP8266";
    else if (/RP2040/i.test(bootLog)) chipGuess = "RP2040";

    return {
      usb_vid_pid: key || "unknown",
      usb_bridge: match.bridge,
      chip_guess: chipGuess,
      mac: mac,
      boot_snippet: bootLog.trim().slice(0, 300),
      captured_at: new Date().toISOString()
    };
  }
};
