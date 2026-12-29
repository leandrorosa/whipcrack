-- Handler names stay lowercase: OSAKit looks them up in lowercase.

on joined(theItems)
	set saved to AppleScript's text item delimiters
	set AppleScript's text item delimiters to character id 31
	set joinedText to theItems as text
	set AppleScript's text item delimiters to saved
	return joinedText
end joined

on playerstatus()
	if application "Music" is not running then return {}
	tell application "Music"
		set stateCode to 0
		if player state is paused then
			set stateCode to 2
		else if player state is not stopped then
			set stateCode to 1
		end if
		set repeatCode to 0
		if song repeat is one then
			set repeatCode to 1
		else if song repeat is all then
			set repeatCode to 2
		end if
		set info to {stateCode, sound volume, shuffle enabled, repeatCode, EQ enabled}
		try
			set t to current track
			set info to info & {player position, name of t, artist of t, duration of t, persistent ID of t}
			set info to info & {bit rate of t, sample rate of t}
		end try
		return info
	end tell
end playerstatus

on transport(verb)
	tell application "Music"
		if verb is "play" then
			play
		else if verb is "pause" then
			playpause
		else if verb is "stop" then
			stop
		else if verb is "next" then
			next track
		else if verb is "previous" then
			previous track
		end if
	end tell
end transport

on setvolume(level)
	tell application "Music" to set sound volume to level
end setvolume

on seek(seconds)
	tell application "Music" to set player position to seconds
end seek

on setshuffle(flag)
	tell application "Music" to set shuffle enabled to flag
end setshuffle

on setrepeat(repeatCode)
	tell application "Music"
		if repeatCode is 0 then
			set song repeat to off
		else if repeatCode is 1 then
			set song repeat to one
		else
			set song repeat to all
		end if
	end tell
end setrepeat

on listplaylists()
	tell application "Music"
		set ids to persistent ID of playlists
		set titles to name of playlists
	end tell
	return {joined(ids), joined(titles)}
end listplaylists

on listtracks(playlistID)
	tell application "Music"
		set p to first playlist whose persistent ID is playlistID
		if (count of tracks of p) is 0 then return {}
		set ids to persistent ID of tracks of p
		set titles to name of tracks of p
		set artistNames to artist of tracks of p
		set lengths to time of tracks of p
	end tell
	return {joined(ids), joined(titles), joined(artistNames), joined(lengths)}
end listtracks

on playtrack(playlistID, trackID)
	tell application "Music"
		set p to first playlist whose persistent ID is playlistID
		play (first track of p whose persistent ID is trackID)
	end tell
end playtrack

on eqstate()
	tell application "Music"
		set p to current EQ preset
		set levels to {preamp of p, band 1 of p, band 2 of p, band 3 of p, band 4 of p, band 5 of p, band 6 of p, band 7 of p, band 8 of p, band 9 of p, band 10 of p}
		set presetNames to name of EQ presets
	end tell
	return levels & {joined(presetNames)}
end eqstate

on seteqenabled(flag)
	tell application "Music" to set EQ enabled to flag
end seteqenabled

on selectpreset(presetName)
	tell application "Music" to set current EQ preset to EQ preset presetName
end selectpreset

-- Slider moves go to our own preset, so the user's presets are never changed.
on setlevels(levels)
	tell application "Music"
		if not (exists EQ preset "AppleAmp") then make new EQ preset with properties {name:"AppleAmp"}
		set p to EQ preset "AppleAmp"
		set preamp of p to item 1 of levels
		set band 1 of p to item 2 of levels
		set band 2 of p to item 3 of levels
		set band 3 of p to item 4 of levels
		set band 4 of p to item 5 of levels
		set band 5 of p to item 6 of levels
		set band 6 of p to item 7 of levels
		set band 7 of p to item 8 of levels
		set band 8 of p to item 9 of levels
		set band 9 of p to item 10 of levels
		set band 10 of p to item 11 of levels
		set current EQ preset to p
	end tell
end setlevels

on listalbumtracks()
	tell application "Music"
		set p to library playlist 1
		if (count of tracks of p) is 0 then return {}
		set ids to persistent ID of tracks of p
		set titles to name of tracks of p
		set artistNames to artist of tracks of p
		set lengths to time of tracks of p
		set albumNames to album of tracks of p
		set albumArtistNames to album artist of tracks of p
		set compilationFlags to compilation of tracks of p
		set favoriteFlags to album favorited of tracks of p
		set discs to disc number of tracks of p
		set positions to track number of tracks of p
	end tell
	return {joined(ids), joined(titles), joined(artistNames), joined(lengths), joined(albumNames), joined(albumArtistNames), joined(compilationFlags), joined(favoriteFlags), joined(discs), joined(positions)}
end listalbumtracks

-- Music cannot play an album as a queue, so its tracks go into a playlist of our own.
-- Only a playlist with both our saved ID and our name is ever deleted.
on playalbum(oldPlaylistID, trackIDs, startIndex)
	tell application "Music"
		if oldPlaylistID is not "" then
			set oldPlaylists to (user playlists whose persistent ID is oldPlaylistID and name is "AppleAmp Album")
			if (count of oldPlaylists) is 1 then delete (item 1 of oldPlaylists)
		end if
		set p to make new user playlist with properties {name:"AppleAmp Album"}
		set startTrack to 0
		repeat with i from 1 to count of trackIDs
			set trackID to item i of trackIDs
			-- A track that Music cannot copy is skipped, so the rest of the album still plays.
			try
				duplicate (first track of library playlist 1 whose persistent ID is trackID) to p
				if i is startIndex then set startTrack to count of tracks of p
			end try
		end repeat
		-- Play only when the playlist is complete: Music may not queue tracks added later.
		if startTrack > 0 then play track startTrack of p
		return persistent ID of p
	end tell
end playalbum
