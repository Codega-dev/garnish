module example.com/garnish

go 1.25.0

require (
	example.com/omnitable v0.0.0
	github.com/atotto/clipboard v0.1.4
	github.com/hajimehoshi/ebiten/v2 v2.9.9
	github.com/ricochet2200/ariadne v0.1.0
	github.com/ricochet2200/glimmer v0.0.0
	golang.design/x/clipboard v0.7.1
	golang.org/x/tools v0.44.0
)

require (
	codeberg.org/readeck/go-readability/v2 v2.1.2
	github.com/JohannesKaufmann/html-to-markdown v1.6.0
	github.com/PuerkitoBio/goquery v1.9.2
	github.com/go-ole/go-ole v1.3.0
	github.com/moutend/go-wca v0.3.0
	golang.org/x/sys v0.43.0
)

require (
	github.com/andybalholm/cascadia v1.3.3 // indirect
	github.com/coreos/go-oidc/v3 v3.18.0 // indirect
	github.com/go-jose/go-jose/v4 v4.1.4 // indirect
	github.com/go-shiori/dom v0.0.0-20230515143342-73569d674e1c // indirect
	github.com/gogs/chardet v0.0.0-20211120154057-b7413eaefb8f // indirect
	github.com/golang-jwt/jwt/v5 v5.3.1 // indirect
	github.com/itlightning/dateparse v0.2.1 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/pgx/v5 v5.9.2 // indirect
	github.com/jackc/puddle/v2 v2.2.2 // indirect
	github.com/rogpeppe/go-internal v1.16.0 // indirect
	golang.org/x/oauth2 v0.36.0 // indirect
	gopkg.in/yaml.v2 v2.4.0 // indirect
)

require (
	example.com/omni v0.0.0
	github.com/ebitengine/gomobile v0.0.0-20250923094054-ea854a63cce1 // indirect
	github.com/ebitengine/hideconsole v1.0.0 // indirect
	github.com/ebitengine/purego v0.9.0 // indirect
	github.com/fsnotify/fsnotify v1.10.0 // indirect
	github.com/go-text/typesetting v0.3.0 // indirect
	github.com/jezek/xgb v1.1.1 // indirect
	github.com/rivo/uniseg v0.4.7 // indirect
	github.com/srwiley/rasterx v0.0.0-20220730225603-2ab79fcdd4ef // indirect
	github.com/yuin/goldmark v1.8.2 // indirect
	golang.org/x/exp/shiny v0.0.0-20250606033433-dcc06ee1d476 // indirect
	golang.org/x/image v0.36.0
	golang.org/x/mobile v0.0.0-20250606033058-a2a15c67f36f // indirect
	golang.org/x/mod v0.35.0 // indirect
	golang.org/x/net v0.53.0
	golang.org/x/sync v0.20.0 // indirect
	golang.org/x/text v0.37.0 // indirect
)

// Local development checkout of glimmer. Replace with a real version
// requirement when glimmer publishes tagged releases.
replace github.com/ricochet2200/glimmer => ../glimmer

// omnitable is the shared omni-table block model (Find/Parse/Materialize +
// renderers) used by the wiki page's requirements tables. Same local-
// checkout treatment until it tags releases.
replace example.com/omnitable => ../omnitable

// codegen is a sibling module in the same repo — garnish absorbed the
// generation pipeline in-process, replacing the previous HTTP genservice
// hop. Both modules are versioned together.

replace github.com/hajimehoshi/ebiten/v2 => github.com/ricochet2200/ebiten/v2 v2.0.0-20260710120053-5d4f53d7c199

// local checkout until ariadne v0.1.0 is tagged; delete this line then
replace github.com/ricochet2200/ariadne => ../ariadne

replace example.com/omni => ../omni
