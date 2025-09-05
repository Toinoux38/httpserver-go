# HTTP File Server

## Installation

install dependencies:
```
go mod tidy
```

## Usage
 run the server:
```
go run main.go
```
The server will start on `http://localhost:PORTNUMBER`
the port number is chosen based on the first available (smh 8080, 8082, ... basic dev port didn't work, to investigate)

## API Endpoints

- `GET /_files` - returns a JSON array of available files
- `GET /get/<filename>` - Returns the content of the specified file

## Example

add a file to the `files` directory
view available files:
```
curl http://localhost:8080/_files
```
Get file content:
```
curl http://localhost:8080/get/example.txt
```
