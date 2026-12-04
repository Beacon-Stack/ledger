# Tracker

What was watched, and by whom, for the Beacon media stack.

**Tracker** reads the play history from your Plex server and keeps its own
record of it: who played which movie or episode, when, and on what. It
registers with [Pulse](https://github.com/beacon-stack/pulse) so
[Pilot](https://github.com/beacon-stack/pilot) (TV) and
[Prism](https://github.com/beacon-stack/prism) (movies) can find it.

"Tracker" is a working name.

> **Status: early development.** Tracker records completed plays, shows
> what is playing now, and summarises it all. It does not yet record how
> far a stopped play got or how long a play really took, and Pilot and
> Prism do not ask it anything yet.

## What works now

- **Dashboard**: what is playing right now, then for the last 7, 30 or 90
  days or all time: plays and running time, week by week, by day of the
  week and by hour, the most watched shows and movies with their posters,
  and who watched on what. Count by plays or by time.
- **A page per person, movie and show**: one person's summary; who
  watched a movie and when; which episodes of a show have been played,
  and how often.
- **Posters and backdrops** come from Plex through Tracker, so the
  browser never needs the Plex token.
- **History**: every completed play of a movie or episode, newest first,
  with who watched it and on which player. Filter by person, by movies or
  episodes, or by title.
- **Kept after deletion**: a play's title, show, season and episode are
  copied when the play is first seen, so the record survives the file
  being removed from Plex.
- **Self-correcting**: new plays are picked up every five minutes; once a
  day the whole history is read again and anything missed is added. A play
  is never stored twice.
- **Coverage**: `GET /api/v1/coverage` says whether the record can be
  relied on (a server is connected, the last read worked and is recent)
  and how far back it goes. Anything that would act on "this was never
  played" should check it first.

## Run it

```sh
docker compose -f docker/docker-compose.yml up -d
```

Open `http://<host>:8787`, go to **Settings → Media Server**, and enter
your Plex server's address and token. The token must be the server
owner's: Plex shows the play history only to them. Tracker needs network
access to Plex and nothing else; it does not read your media files.

Settings can come from `config.yaml` (see `config.example.yaml`) or from
`TRACKER_*` environment variables.

## API

Interactive docs are at `/api/docs`. The main endpoints:

| Endpoint | What it gives |
|---|---|
| `GET /api/v1/plays` | Plays, newest first. `person_id`, `kind`, `q`, `page`, `per_page` |
| `GET /api/v1/people` | Everyone in the history, with how much they have played |
| `GET /api/v1/coverage` | Whether the record is trustworthy, and since when |
| `GET /api/v1/server` | The media server connection and how its last read went |
| `PUT /api/v1/server` | Set the connection (checked before it is saved) |
| `POST /api/v1/server/read` | Read the whole history again now |

Requests from your local network need no credentials by default. From
elsewhere, log in or send the API key (Settings → Security) as
`X-Api-Key`.

## Development

```sh
make web      # build the frontend into web/static
make build    # bin/tracker
make check    # lint, Go tests, frontend type-check and tests
```

Go 1.25, SQLite (no cgo), React 19 + Vite. See `CLAUDE.md` for the layout
and the rules the tests guard.

## License

MIT
