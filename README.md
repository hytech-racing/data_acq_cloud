## HyTech Data Operations Server

This repo contains the source code for the data ops server.

## Running the server locally

### Starting a MinIO instance

First, create a local MinIO instance as a local proxy for an AWS S3 object store:

```bash
docker run -d --name local-s3 -p 0.0.0.0:9000:9000 -p '[::1]:9000:9000' -p 9001:9001 \
  -e "MINIO_ROOT_USER=minioadmin" \
  -e "MINIO_ROOT_PASSWORD=minioadmin" \
  coollabsio/minio server /data --console-address ":9001"
```

Then, navigate to `localhost:9001` and log in with a username and password of `minioadmin`. Create a bucket
named `hytech_runs`.

### Starting a MongoDB instance

Run `docker system info --format '{{.KernelVersion}}'` in the terminal. If the linux kernel version 
is greater than `7.0.13` or less than `6.19` (not inclusive), you can create a mongodb instance through docker,
like so:

```bash
docker run \
    --name $CONTAINER_NAME \
    -e MONGO_INITDB_ROOT_USERNAME=admin \
    -e MONGO_INITDB_ROOT_PASSWORD=password \
    -p 27017:27017 \
    mongo:latest
```

Otherwise, you have to start a mongodb instance yourself (look at the mongodb docs if you're confused). After 
creating the instance, install the `mongosh` cli and run `mongosh` in the terminal.

In the new mongosh terminal, type `use hytech_db`, and finally `db.getMongo().getURI()`. Ensure that
what you get is something similar to `mongodb://127.0.0.1:27017`.

### Running the server

Create a `.env` file in the `cloud_webserver_v2` directory, and fill it with the following:
```bash
MONGODB_URI=mongodb://host.docker.internal:27017/?maxIdleTimeMS=30000&connectTimeoutMS=5000&serverSelectionTimeoutMS=5000&retryWrites=true
AWS_REGION=us-east-1
AWS_S3_RUN_BUCKET=hytech-runs
AWS_S3_ENDPOINT=http://host.docker.internal:9000
AWS_ACCESS_KEY=minioadmin
AWS_SECRET_KEY=minioadmin
ENV=dev
USING_NON_AWS_COMPATIBLE_STORE=true
GT_OIDC_ISSUER_URL=https://sso.gatech.edu/cas/oidc
GT_OIDC_CLIENT_ID=1144ee23-1585-4eea-bd3e-106d5519e2f1
GT_OIDC_CLIENT_SECRET=ask-sw-leads-for-this
GT_OIDC_REDIRECT_URL=http://localhost:3000/api/auth/oauth2/callback/gatech
GT_OIDC_SCOPES=openid profile email
FRONTEND_URL=http://localhost:5173
DEFAULT_USERNAME=your-gt-username
```
Navigate to the `cloud_webserver_v2` directory, and run `docker compose up --build`. The server should be available at `http://localhost:8080`.

Keep in mind that you **must** ask a software lead for the GT_OIDC_CLIENT_SECRET. Furthermore, this dev setup does not support downloading 
files or viewing graph previews on the `query-frontend`. Visit `http://localhost:9001` to download these files instead.  

# Server Management

To gain access to admin controls for the data ops server, you need to have wireguard installed. Ask someone with wireguard access to give you 
a `.conf` file, and add it in wireguard.

The DOPS server relies on 2 different PCs. The DOPS PC runs the code for the server, but it's locked behind wireguard, which makes it not 
accessible publicly. Meanwhile, the bookstack PC (which, as you can guess, also hosts the bookstack wiki) forwards any http requests
from users to the DOPS PC.

Each PC has their own portainer instance and nginx proxy manager instance. The necessary URLs and logins can be found on the 
"public logins" page on the bookstack: https://wiki.hytechracing.org/books/software/page/public-logins

