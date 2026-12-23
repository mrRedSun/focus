package recognise

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// genericWords are what device names consist of when nobody chose one:
// product and system words, and filler. "MacBook-Pro-2" has nothing else;
// "Zephyrs-MacBook-Pro" does.
var genericWords = wordSet(`
	apple mac macbook book imac macmini macos osx iphone ipad ipod ios ipados watch tv homepod vision
	pro air mini max plus ultra studio neo se xr xs touch retina
	android galaxy samsung pixel google nexus xiaomi redmi poco huawei honor oneplus oppo vivo realme
	motorola moto nokia sony xperia lg htc fairphone nothing fold flip note tab lite fe
	windows win microsoft surface linux ubuntu debian fedora raspberry raspberrypi pi chromebook chrome
	lenovo thinkpad ideapad dell xps latitude inspiron hp elitebook asus acer msi intel amd arm nvidia
	localhost local localdomain host hostname unknown unnamed none null default generic
	device computer laptop notebook desktop pc workstation server phone smartphone mobile cell tablet
	home house office work guest user admin administrator owner root test client wifi wlan lan
	my the new old of by for inch in gen generation st nd rd th
	von vom van der die das de di da do du del des la le les el
`)

func wordSet(list string) map[string]bool {
	set := map[string]bool{}
	for _, w := range strings.Fields(list) {
		set[w] = true
	}
	return set
}

// Distinctive reports whether a device name says more than what the device
// is, so that two devices with it are very likely the same one. Default
// names, also numbered or run together ("MacBookPro (2)", "iPhone-16e"),
// are not distinctive.
func Distinctive(name string) bool {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) && r != '\'' && r != '’'
	})
	for _, w := range words {
		// Digits only number a name; a single letter is a rest of a model
		// ("M3", "16e") or of a possessive.
		letters := strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsMark(r) {
				return r
			}
			return -1
		}, w)
		if utf8.RuneCountInString(letters) >= 2 && !generic(letters) {
			return true
		}
	}
	return false
}

// generic reports whether word is made of generic words only.
func generic(word string) bool {
	if word == "" || genericWords[word] {
		return true
	}
	for i := 2; i < len(word); i++ {
		if genericWords[word[:i]] && generic(word[i:]) {
			return true
		}
	}
	return false
}
