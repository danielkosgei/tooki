module github.com/danielkosgei/tooki

go 1.25.0

require (
	github.com/bwmarrin/discordgo v0.28.1
	layeh.com/gopus v0.0.0-20210501142526-1ee02d434e32
)

require (
	github.com/cloudflare/circl v1.6.3 // indirect
	github.com/gorilla/websocket v1.5.3 // indirect
	golang.org/x/crypto v0.32.0 // indirect
	golang.org/x/sys v0.29.0 // indirect
)

// DAVE/E2EE voice support (required since Discord enforcement, Mar 2026).
replace github.com/bwmarrin/discordgo => github.com/yeongaori/discordgo-fork v0.0.0-20260413101859-91c4b536af02
