FROM node:20-alpine

WORKDIR /app

RUN npm install -g json-server

COPY db.json .

EXPOSE 3000

CMD ["json-server", "db.json", "--port", "3000", "--host", "0.0.0.0"]
