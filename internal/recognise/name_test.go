package recognise

import "testing"

func TestDistinctive(t *testing.T) {
	for name, want := range map[string]bool{
		"": false, "-": false, "2": false,
		"Mac": false, "mac-2": false, "MacBook": false, "MacBook-Pro": false, "MacBook-Air": false,
		"MacBook-Pro-2": false, "MacBookPro": false, "MacBook Pro (2)": false, "macbookpro16": false, "MacBook-Pro-16-inch": false,
		"MacBook-Pro-M3-Max": false, "Mac-mini": false, "iMac": false, "My-MacBook": false,
		"iPhone": false, "iPhone-2": false, "iPhone15": false, "iPhone-16e": false, "iPhone-15-Pro-Max": false, "iPhone-SE": false,
		"iPad": false, "iPad-Air-5th-gen": false, "Apple-TV": false, "Apple-Watch": false,
		"Android": false, "Android-2": false, "Galaxy-S24-Ultra": false, "Pixel-9": false,
		"localhost": false, "localhost-3": false, "Desktop": false, "Laptop_1": false, "Windows-PC": false, "unknown": false,
		"iPhone-de": false, "s-iPhone": false,

		"Zephyr": true, "zephyr-2": true, "Zephyrs-MacBook-Pro": true, "Zephyr’s iPhone": true, "Zephyr's-Mac": true,
		"MacBook-Pro-von-Zephyr": true, "Zoë": true, "山田のiPhone": true, "android-1a2b3c4d5e": true,
		"work-quokka": true, "Jo-iPad": true,
	} {
		if got := Distinctive(name); got != want {
			t.Errorf("Distinctive(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestPrivateAddress(t *testing.T) {
	for mac, want := range map[string]bool{
		"02:00:00:00:00:01": true, "da:00:00:00:00:01": true, "0e:00:00:00:00:01": true,
		"00:00:5e:00:53:01": false, // burnt in
		"03:00:00:00:00:01": false, // multicast
		"10.1.0.2":          false, "": false,
	} {
		if got := PrivateAddress(mac); got != want {
			t.Errorf("PrivateAddress(%q) = %v, want %v", mac, got, want)
		}
	}
}
