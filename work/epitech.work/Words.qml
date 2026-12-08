import QtQuick
import qs.Commons as Commons
import "Model.js" as Model

// The plugin's strings and how it writes numbers and times, following the
// Omarchy language live. Call these inside bindings so a language switch
// re-renders them.
QtObject {
  id: root

  readonly property QtObject strings: Commons.Translations { directory: Qt.resolvedUrl("i18n") }
  readonly property var locale: Qt.locale(Commons.I18n.formatLocale)
  // Read by every function below, so their bindings follow a switch.
  readonly property string language: strings.language

  function t(key) { return root.language, root.strings.t(key) }
  function tn(key, n) { return root.language, root.strings.tn(key, n).arg(Commons.I18n.formatNumber(n)) }

  // Digits in the language's own script (the clock does the same).
  function digits(text) {
    return String(text).replace(/[0-9]/g, function(d) { return Commons.I18n.formatNumber(Number(d)) })
  }

  // "32:10", "1:02:05".
  function clock(seconds) {
    return digits(Model.clockText(seconds))
  }

  // "2h41", "4h", "45 min".
  function duration(seconds) {
    var hm = Model.hoursMinutes(seconds)
    if (hm.h > 0 && hm.m > 0) return t("duration.hm").arg(digits(hm.h)).arg(digits((hm.m < 10 ? "0" : "") + hm.m))
    if (hm.h > 0 || hm.m === 0) return t("duration.h").arg(digits(hm.h))
    return t("duration.m").arg(digits(hm.m))
  }

  // A goal is whole or half hours: "4h", "3h30".
  function goal(seconds) {
    return duration(seconds)
  }

  function timeOfDay(ms) {
    if (!isFinite(ms)) return ""
    return new Date(ms).toLocaleTimeString(root.locale, Locale.ShortFormat)
  }

  function phase(kind) {
    return t("phase." + (Model.KINDS.indexOf(kind) >= 0 ? kind : "off"))
  }

  function weekday(day) {
    // Model.js gives JS weekdays (Sunday = 0); Qt wants Monday = 1 .. Sunday = 7.
    return root.language, root.locale.dayName(day === 0 ? 7 : day, Locale.NarrowFormat)
  }
}
