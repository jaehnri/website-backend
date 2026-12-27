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

### Journal

The entries are in the bucket of `GCS_BUCKET_ENV`, in `journal/entries.json`, and their pictures are in `journal/pictures/`. Only my Google accounts can write them. What visitors draw waits for my approval in `journal/drawings.json`. What they ask me waits for my answer in `journal/questions.json`.

Each browser stays logged in for 30 days. Deleting `journal/sessions.json` logs me out of all of them.

The service account of Cloud Run has to be able to write in that bucket. The role **Storage Object User** is enough.

To set up the login:

1. Open the [Google Auth Platform](https://console.cloud.google.com/auth/overview) and click on **Get started**. The **Audience** has to be **External**, because **Personal** only lets one account in and can't be changed later. There's nothing to publish or verify, since [the login only asks for the name and the e-mail](https://support.google.com/cloud/answer/15549945).
2. In [Clients](https://console.cloud.google.com/auth/clients), create a client for a **Web application**, with `https://www.joaohenri.io` in **Authorized JavaScript origins**.
3. Set these environment variables:
   - `GOOGLE_CLIENT_ID_ENV`: the client ID. It isn't a secret.
   - `AUTHOR_EMAILS_ENV`: the e-mails that can write, separated by commas.

Everything else works without this, but nobody can write.

### E-mails

Each drawing and each question can also arrive in my e-mail, with a button to put it in the journal or to answer it. So do the albums that visitors recommend, because Spotify's queue only takes songs. This is optional, but without it nobody can recommend an album:

1. Create an account on [Resend](https://resend.com) with the e-mail that should get the drawings. It's free for [up to 100 e-mails per day](https://resend.com/pricing).
2. In [API keys](https://resend.com/api-keys), create one with **Sending access**, so that it can't do anything else.
3. Set these environment variables:
   - `RESEND_KEY_ENV`: the API key.
   - `EMAIL_ENV`: the e-mail of the account. Resend [doesn't send to any other](https://resend.com/docs/knowledge-base/403-error-resend-dev-domain) without a domain.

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
