-- Zaslon notification helper. It posts one notification and quits.
-- The title and the body come base64 encoded in the environment of the launch
-- (open --env), so text never becomes script source and non-ASCII text survives.
on run
	set theBody to my decoded("ZASLON_BODY")
	if theBody is "" then return
	set theTitle to my decoded("ZASLON_TITLE")
	display notification theBody with title theTitle
end run

on decoded(name)
	set v to system attribute name
	if v is "" then return ""
	return (do shell script "printf %s " & quoted form of v & " | /usr/bin/base64 -D") as «class utf8»
end decoded
