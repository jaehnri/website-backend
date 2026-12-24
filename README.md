# website-backend
Back-end for joaohenri.io.

## Running locally

### Spotify API
A valid Spotify integration is required to run this API. 
See https://developer.spotify.com/dashboard.

This specific integration requires access to:
- Web API
- Web Playback SDK

### Refresh token

Spotify [expires refresh tokens 6 months after you authorize the app](https://developer.spotify.com/personal/documentation/web-api/concepts/refresh-tokens#refresh-token-lifetime), so this has to be redone twice a year. It also has to be redone when the app needs a new permission:

1. In https://developer.spotify.com/dashboard, add `http://127.0.0.1:8888/callback` to the Redirect URIs of the app. This is only needed once.
2. Set `CLIENT_ID_ENV` and `CLIENT_SECRET_ENV`. A `.env` file also works.
3. Run `make refresh-token`, open the URL that it prints and approve.

To get a new token and update production with it:
```bash
TOKEN=$(make refresh-token) && gcloud run services update website-backend \
  --region us-central1 --update-env-vars "REFRESH_TOKEN_ENV=$TOKEN"
```

Without Go, a browser and `curl` are enough:

1. Put the client ID at the end of this URL, open it and approve. The page that opens has a code in its address, after `code=`.
   ```
   https://accounts.spotify.com/authorize?response_type=code&redirect_uri=https%3A%2F%2Fwww.joaohenri.io%2F&scope=user-read-currently-playing%20user-read-recently-played%20user-modify-playback-state%20playlist-modify-public%20playlist-modify-private%20user-top-read&client_id=
   ```
2. Trade the code for a token right away, since it expires quickly. `curl` asks for the client secret.
   ```bash
   curl https://accounts.spotify.com/api/token -u <client ID> -d grant_type=authorization_code \
     -d redirect_uri=https://www.joaohenri.io/ -d code=<code>
   ```

### Playlist

The songs that visitors add to the queue are also saved in a playlist. Create one on Spotify, copy its link and set `PLAYLIST_ID_ENV` to the part after `/playlist/`, without the `?si=...`.

This is optional. Without it, songs only go to the queue.

### Executing

Set these 3 environment variables:
- CLIENT_ID_ENV
- CLIENT_SECRET_ENV
- REFRESH_TOKEN_ENV

The first two are available at https://developer.spotify.com/dashboard. The third was picked up in the last step.

Then, simply:
```bash
make run
```
