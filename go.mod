module github.com/npillmayer/docrender

go 1.27.4

require (
	github.com/carlos7ags/folio v0.11.0
	github.com/npillmayer/cords v0.1.2-alpha.3
	github.com/npillmayer/css-box-layout v0.0.0
	github.com/npillmayer/khipu v0.0.0
	github.com/npillmayer/pagelayout v0.0.0
	github.com/npillmayer/typography v0.0.0
	github.com/npillmayer/uax v0.3.0-alpha1.0.20261208153712-7a046efcdcb2
	golang.org/x/image v0.47.0
	golang.org/x/text v0.43.0
)

require (
	github.com/andybalholm/cascadia v1.3.3 // indirect
	github.com/davecgh/go-spew v1.1.1 // indirect
	github.com/gorilla/css v1.0.0 // indirect
	github.com/jolestar/go-commons-pool v2.0.0+incompatible // indirect
	github.com/npillmayer/arithm v0.0.0 // indirect
	github.com/npillmayer/opentype v0.0.0 // indirect
	github.com/npillmayer/schuko v0.2.0-alpha.3.0.20261128202021-1177733594de // indirect
	github.com/npillmayer/tree v0.0.0-20260127205735-9aa4bb66c981 // indirect
	github.com/npillmayer/w3c-dom v0.0.0 // indirect
	github.com/rivo/uniseg v0.4.7 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/net v0.61.0 // indirect
)

replace github.com/npillmayer/typography => ../typography

replace github.com/npillmayer/khipu => ../khipu

replace github.com/npillmayer/opentype => ../opentype

replace github.com/npillmayer/cords => ../cords

replace github.com/npillmayer/uax => ../uax

replace github.com/npillmayer/schuko => ../schuko

// Pagelayout integration stays in adapter/pagelayout; its source dependencies
// use the same sibling development checkouts as the typesetting pipeline.
replace github.com/npillmayer/pagelayout => ../pagelayout

replace github.com/npillmayer/css-box-layout => ../css-box-layout

replace github.com/npillmayer/w3c-dom => ../w3c-dom

replace github.com/npillmayer/tree => ../tree

replace github.com/npillmayer/arithm => ../arithm
