package geoip

// providers are the names people know Uzbekistan's networks by, by AS
// number: the ASN database gives only the company's registered name, such
// as "UNITEL LLC" for Beeline.
var providers = map[int64]string{
	8193:   "Uztelecom",
	201767: "Uztelecom",
	41202:  "Beeline",
	64466:  "Mobiuz",
	49273:  "Ucell",
	12365:  "Sarkor Telecom",
	43060:  "iPlus",
	209033: "CityNet",
}

// Provider is the name people know the network asn by, or "" when it is
// not one of those named.
func Provider(asn int64) string {
	return providers[asn]
}
