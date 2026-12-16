import "@testing-library/jest-dom/vitest";
import i18n from "../lib/i18n";

Object.defineProperty(window, "matchMedia", {
  writable: true,
  value: (query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addListener: () => {},
    removeListener: () => {},
    addEventListener: () => {},
    removeEventListener: () => {},
    dispatchEvent: () => false,
  }),
});

if (i18n.isInitialized) {
  void i18n.changeLanguage("en-US");
} else {
  void i18n.init().then(() => i18n.changeLanguage("en-US"));
}
