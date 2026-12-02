package system

// appendFlag is zero on Windows: an O_APPEND handle there has no right to
// truncate the file, which the repair of a torn final line needs. The log
// writer moves to the end of the file before every write, which is safe
// because the writer holds the log lock.
const appendFlag = 0
