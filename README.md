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

Spotify [expires refresh tokens 6 months after you authorize the app](https://developer.spotify.com/personal/documentation/web-api/concepts/refresh-tokens#refresh-token-lifetime), so this has to be redone twice a year:

1. In https://developer.spotify.com/dashboard, add `http://127.0.0.1:8888/callback` to the Redirect URIs of the app. This is only needed once.
2. Set `CLIENT_ID_ENV` and `CLIENT_SECRET_ENV`. A `.env` file also works.
3. Run `make refresh-token`, open the URL that it prints and approve.

To get a new token and update production with it:
```bash
TOKEN=$(make refresh-token) && gcloud run services update website-backend \
  --region us-central1 --update-env-vars "REFRESH_TOKEN_ENV=$TOKEN"
```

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
