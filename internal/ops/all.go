package ops

var qualities = []string{"balanced", "high", "small"}

var All = []*Op{
	convertOp, compressOp, trimOp, audioOp, gifOp, resizeOp,
	speedOp, rotateOp, filterOp, mergeOp, framesOp, subsOp, infoOp,
}

var infoOp = &Op{Name: "info", Desc: "what's inside this file", Inspect: true}
