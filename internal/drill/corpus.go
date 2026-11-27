package drill

var transcribeLines = [][]string{
	{"e4", "e5", "Qh5", "Nc6", "Bc4", "Nf6", "Qxf7#"},
	{"e4", "e5", "Nf3", "Nc6", "Bc4", "Bc5", "c3", "Nf6", "d3", "d6", "O-O", "O-O"},
	{"d4", "d5", "c4", "e6", "Nc3", "Nf6", "Bg5", "Be7", "e3", "O-O", "Nf3", "h6", "Bh4", "b6"},
	{"e4", "c5", "Nf3", "d6", "d4", "cxd4", "Nxd4", "Nf6", "Nc3", "a6", "Be3", "e5", "Nb3", "Be6"},
	{"e4", "e6", "d4", "d5", "Nc3", "Nf6", "Bg5", "Be7", "e5", "Nfd7", "Bxe7", "Qxe7"},
	{"d4", "d5", "Nf3", "Nf6", "Bf4", "e6", "e3", "c5", "c3", "Nc6", "Nbd2", "Bd6", "Bg3", "O-O"},
}

type ambiguityCase struct {
	FEN string
	SAN string
}

var ambiguityCases = []ambiguityCase{
	{FEN: "rnbqkb1r/pppppppp/5n2/8/8/5N2/PPP1P1PP/RNBQKB1R w KQkq - 0 4", SAN: "Nbd2"},
	{FEN: "4R3/7k/8/8/8/8/8/K3R3 w - - 0 1", SAN: "R1e2"},
	{FEN: "3k4/8/8/8/8/K7/8/R6R w - - 0 1", SAN: "Rae1"},
	{FEN: "3Q4/8/8/8/Q2Q4/8/8/K6k w - - 0 1", SAN: "Qd4d7"},
	{FEN: "7k/8/8/8/8/5N2/3r4/1N2K3 w - - 0 1", SAN: "Nbxd2"},
}
