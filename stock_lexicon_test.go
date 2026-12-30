package main

import "testing"

// 30-language stock lexicon samples: out / in / order per language.
var stockLexiconSamples = []struct{ lang, out, in, order string }{
	{"en", "Out of Stock", "In Stock", "Order Now"},
	{"zh", "缺货", "有货", "立即购买"},
	{"tr", "Stokta Yok", "Stokta Var", "Sipariş Ver"},
	{"de", "Ausverkauft", "Auf Lager", "Jetzt bestellen"},
	{"fr", "Rupture de stock", "En stock", "Commander"},
	{"ru", "Нет в наличии", "В наличии", "Заказать"},
	{"es", "Agotado", "En stock", "Comprar"},
	{"pt", "Esgotado", "Em estoque", "Comprar"},
	{"it", "Esaurito", "Disponibile", "Ordina"},
	{"nl", "Uitverkocht", "Op voorraad", "Bestellen"},
	{"ja", "在庫なし", "在庫あり", "注文する"},
	{"ko", "품절", "재고 있음", "주문하기"},
	{"ar", "غير متوفر", "متوفر", "اطلب الآن"},
	{"hi", "स्टॉक में नहीं", "स्टॉक में है", "ऑर्डर करें"},
	{"pl", "Brak w magazynie", "W magazynie", "Zamów teraz"},
	{"cs", "Vyprodáno", "Skladem", "Objednat"},
	{"sv", "Slut i lager", "I lager", "Beställ"},
	{"no", "Utsolgt", "På lager", "Bestill"},
	{"da", "Udsolgt", "På lager", "Bestil"},
	{"fi", "Loppuunmyyty", "Varastossa", "Tilaa"},
	{"el", "Εξαντλήθηκε", "Σε απόθεμα", "Παραγγελία"},
	{"hu", "Elfogyott", "Készleten", "Rendelés"},
	{"ro", "Stoc epuizat", "În stoc", "Comandă"},
	{"uk", "Немає в наявності", "В наявності", "Замовити"},
	{"vi", "Hết hàng", "Còn hàng", "Đặt hàng"},
	{"th", "สินค้าหมด", "มีสินค้า", "สั่งซื้อ"},
	{"id", "Stok habis", "Stok tersedia", "Pesan sekarang"},
	{"ms", "Kehabisan stok", "Dalam stok", "Pesan sekarang"},
	{"fil", "Wala sa stock", "May stock", "Bilhin"},
	{"he", "אזל מהמלאי", "במלאי", "הזמן עכשיו"},
}

func TestStockLexicon30Languages(t *testing.T) {
	if len(stockLexiconSamples) != 30 {
		t.Fatalf("samples = %d, want 30 languages", len(stockLexiconSamples))
	}
	for _, s := range stockLexiconSamples {
		if !outWordsRe.MatchString(s.out) {
			t.Errorf("%s out %q not matched", s.lang, s.out)
		}
		if !inWordsRe.MatchString(s.in) {
			t.Errorf("%s in %q not matched", s.lang, s.in)
		}
		if !buyLinkRe.MatchString(s.order) {
			t.Errorf("%s order %q not matched", s.lang, s.order)
		}
	}
}

// In-stock phrases that are substrings of sold-out phrases must still
// verdict out when the full sold-out phrase is present (out checked
// first in probeStock).
func TestStockLexiconOutBeatsInSubstring(t *testing.T) {
	for _, txt := range []string{"Нет в наличии", "Unavailable", "Stokta Yok", "Немає в наявності"} {
		if !outWordsRe.MatchString(txt) {
			t.Errorf("%q should match out words", txt)
		}
	}
}
