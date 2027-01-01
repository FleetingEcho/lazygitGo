package aichat

// Problem is something wrong that the client itself says, in words that can be
// translated. What a server says is an APIError.
type Problem string

func (p Problem) Error() string { return string(p) }

const (
	NotAddress    Problem = "This is not an address."
	NoScheme      Problem = "The address has to begin with https:// or http://."
	SecretInside  Problem = "The address must not have a user name or password in it."
	QueryInside   Problem = "The address must not have ? or # in it."
	OddKey        Problem = "The API key has a space or another character that no key has."
	NoStream      Problem = "The server does not send its answer piece by piece."
	BadList       Problem = "The server's list of models cannot be read."
	BadAnswer     Problem = "The server's answer cannot be read."
	BadCall       Problem = "The model called a tool in a way that cannot be read."
	BrokeOff      Problem = "The answer broke off."
	WentQuiet     Problem = "The server sent nothing for a long time, so the answer was stopped."
	StoppedInside Problem = "The server stopped with an error."
	SentElsewhere Problem = "The server sends to another address. It is not followed, because the key would go along."
)

// Problems are all of them, for the translations.
var Problems = []Problem{NotAddress, NoScheme, SecretInside, QueryInside, OddKey, NoStream, BadList, BadAnswer, BadCall, BrokeOff, WentQuiet, StoppedInside, SentElsewhere}
