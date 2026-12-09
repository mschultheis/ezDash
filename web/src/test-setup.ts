// Unit tests assert the German texts unless a test sets another locale:
// pin the UI language like ezdash.yaml `language: de` would.
document.documentElement.dataset.language = 'de'
localStorage.clear()
