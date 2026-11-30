package spots

// Category groups spots that must not share a board. When a board takes a
// spot, every other spot of its category leaves the pool for that board.
type Category string

// The categories.
const (
	Abilities           Category = "abilities"
	AemberGen           Category = "aember-gen"
	AemberLoss          Category = "aember-loss"
	ArchiveCount        Category = "archive-count"
	Artifacts           Category = "artifacts"
	BoardWipes          Category = "board-wipes"
	BonusCount          Category = "bonus-count"
	CCCombos            Category = "c-c-combos"
	CaptureSteal        Category = "capture-steal"
	CardText            Category = "card-text"
	ControlChange       Category = "control-change"
	CreaturePower       Category = "creature-power"
	Decks               Category = "decks"
	DiscardType         Category = "discard-type"
	DrawCount           Category = "draw-count"
	EmptyDeck           Category = "empty-deck"
	EnrageCount         Category = "enrage-count"
	ForgeCost           Category = "forge-cost"
	GameTokens          Category = "game-tokens"
	HandMgmt            Category = "hand-mgmt"
	House               Category = "house"
	HouseChoice         Category = "house-choice"
	HouseCombo          Category = "house-combo"
	InPlayManipulation  Category = "in-play-manipulation"
	Interrupt           Category = "interrupt"
	KeyCheat            Category = "key-cheat"
	KeyCount            Category = "key-count"
	Keywords            Category = "keywords"
	MultiHouse          Category = "multi-house"
	NamedCardEasy       Category = "named-card-easy"
	NamedCardMedium     Category = "named-card-medium"
	NamedCardHard       Category = "named-card-hard"
	NamedCardImpossible Category = "named-card-impossible"
	OutOfManipulation   Category = "out-of-manipulation"
	OutOfPlayZonesCount Category = "out-of-play-zones-count"
	Perspective         Category = "perspective"
	Prophecies          Category = "prophecies"
	PurgedCount         Category = "purged-count"
	Rarity              Category = "rarity"
	ShuffleCount        Category = "shuffle-count"
	Social              Category = "social"
	StunCount           Category = "stun-count"
	Tide                Category = "tide"
	TimeRules           Category = "time-rules"
	TokenCreatureCount  Category = "token-creature-count"
	TraitEasy           Category = "trait-easy"
	TraitHard           Category = "trait-hard"
	TraitImpossible     Category = "trait-impossible"
	TraitMedium         Category = "trait-medium"
	TrapCard            Category = "trap-card"
	TypeChange          Category = "type-change"
	UpgradeCount        Category = "upgrade-count"
	Usage               Category = "usage"
	WardCount           Category = "ward-count"
)

// Categories lists every category.
var Categories = []Category{
	Abilities,
	AemberGen,
	AemberLoss,
	ArchiveCount,
	Artifacts,
	BoardWipes,
	BonusCount,
	CCCombos,
	CaptureSteal,
	CardText,
	ControlChange,
	CreaturePower,
	Decks,
	DiscardType,
	DrawCount,
	EmptyDeck,
	EnrageCount,
	ForgeCost,
	GameTokens,
	HandMgmt,
	House,
	HouseChoice,
	HouseCombo,
	InPlayManipulation,
	Interrupt,
	KeyCheat,
	KeyCount,
	Keywords,
	MultiHouse,
	NamedCardEasy,
	NamedCardMedium,
	NamedCardHard,
	NamedCardImpossible,
	OutOfManipulation,
	OutOfPlayZonesCount,
	Perspective,
	Prophecies,
	PurgedCount,
	Rarity,
	ShuffleCount,
	Social,
	StunCount,
	Tide,
	TimeRules,
	TokenCreatureCount,
	TraitEasy,
	TraitHard,
	TraitImpossible,
	TraitMedium,
	TrapCard,
	TypeChange,
	UpgradeCount,
	Usage,
	WardCount,
}
