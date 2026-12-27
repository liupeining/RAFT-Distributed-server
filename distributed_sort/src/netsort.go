package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"os"
	"sort"
	"strconv"
	"sync"
	"time"

	"gopkg.in/yaml.v2"
)

type Record struct {
	Key   [10]byte
	Value [90]byte
}

var recordsChan = make(chan Record)
var records []Record
var recordsDone = make(chan struct{})

type ServerConfigs struct {
	Servers []struct {
		ServerId int    `yaml:"serverId"`
		Host     string `yaml:"host"`
		Port     string `yaml:"port"`
	} `yaml:"servers"`
}

func readServerConfigs(configPath string) ServerConfigs {
	f, err := os.ReadFile(configPath)
	if err != nil {
		log.Fatalf("could not read config file %s : %v", configPath, err)
	}
	scs := ServerConfigs{}
	err = yaml.Unmarshal(f, &scs)
	fatalOnError(err, "Could not parse config file")
	return scs
}

func fatalOnError(err error, msg string) {
	if err != nil {
		log.Fatalf("%s: %v", msg, err)
	}
}

func initListener(serverId int, serverAddress string, scs ServerConfigs) net.Listener {
	listener, err := net.Listen("tcp", serverAddress)
	fatalOnError(err, fmt.Sprintf("Server %d could not listen on %s", serverId, serverAddress))
	return listener
}

func handleConnection(conn net.Conn, wg *sync.WaitGroup) {
	defer conn.Close()
	defer wg.Done()
	reader := bufio.NewReader(conn)
	buffer := make([]byte, 101)
	for {
		_, err := io.ReadFull(reader, buffer)
		fatalOnError(err, "Lost the connection before the last record arrived")
		if buffer[0] == 1 {
			return
		}
		recordsChan <- buffer2Record(buffer)
	}
}

func getBufferID(buffer []byte, nodesCount int) int {
	if nodesCount <= 1 {
		return 0
	}
	bits := int(math.Ceil(math.Log2(float64(nodesCount))))
	mask := (1<<bits - 1) << (8 - bits)
	return int((buffer[1] & byte(mask)) >> (8 - bits))
}

func buffer2Record(buffer []byte) Record {
	var record Record
	copy(record.Key[:], buffer[1:11])
	copy(record.Value[:], buffer[11:])
	return record
}

// acceptConnections waits for one connection from every other server.
func acceptConnections(listener net.Listener, wg *sync.WaitGroup, count int) {
	for i := 0; i < count; i++ {
		conn, err := listener.Accept()
		fatalOnError(err, "Could not accept connection")
		go handleConnection(conn, wg)
	}
}

func connectToServer(address string) net.Conn {
	for {
		conn, err := net.Dial("tcp", address)
		if err != nil {
			time.Sleep(250 * time.Millisecond)
			continue
		}
		return conn
	}
}

// connectToAllServers returns one connection per server, in server order. The
// entry for this server itself stays nil.
func connectToAllServers(scs ServerConfigs, serverId int) []net.Conn {
	conns := make([]net.Conn, len(scs.Servers))
	for i, server := range scs.Servers {
		if i != serverId {
			conns[i] = connectToServer(net.JoinHostPort(server.Host, server.Port))
		}
	}
	return conns
}

func openInputFile(inputFilePath string) *os.File {
	file, err := os.Open(inputFilePath)
	fatalOnError(err, fmt.Sprintf("Error in opening input file %s", inputFilePath))
	return file
}

func processRecords() {
	for record := range recordsChan {
		records = append(records, record)
	}
	close(recordsDone)
}

func connsClose(conns []net.Conn) {
	for _, conn := range conns {
		if conn != nil {
			conn.Close()
		}
	}
}

// sendRecords sends every record to the server that owns its key range. The
// first byte of a message tells whether it is a record (0) or the end (1).
func sendRecords(inputFile *os.File, conns []net.Conn, serverId int, nodesCount int) {
	writers := make([]*bufio.Writer, len(conns))
	for i, conn := range conns {
		if conn != nil {
			writers[i] = bufio.NewWriter(conn)
		}
	}

	reader := bufio.NewReader(inputFile)
	buffer := make([]byte, 101)
	for {
		_, err := io.ReadFull(reader, buffer[1:])
		if err == io.EOF {
			break
		}
		fatalOnError(err, "Error in reading input file")
		owner := getBufferID(buffer, nodesCount)
		if owner == serverId {
			recordsChan <- buffer2Record(buffer)
		} else {
			_, err := writers[owner].Write(buffer)
			fatalOnError(err, "Error in writing to connection")
		}
	}

	buffer[0] = 1
	for _, writer := range writers {
		if writer == nil {
			continue
		}
		_, err := writer.Write(buffer)
		fatalOnError(err, "Error in writing to connection")
		fatalOnError(writer.Flush(), "Error in writing to connection")
	}
}

func sortRecordsAndSave(outputFilePath string) {
	sort.Slice(records, func(i, j int) bool {
		return bytes.Compare(records[i].Key[:], records[j].Key[:]) < 0
	})
	output, err := os.Create(outputFilePath)
	fatalOnError(err, fmt.Sprintf("Error in creating output file %s", outputFilePath))
	defer output.Close()
	writer := bufio.NewWriter(output)
	for _, record := range records {
		writer.Write(record.Key[:])
		writer.Write(record.Value[:])
	}
	fatalOnError(writer.Flush(), "Error in writing to file")
}

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)

	if len(os.Args) != 5 {
		log.Fatal("Usage : ./netsort {serverId} {inputFilePath} {outputFilePath} {configFilePath}")
	}

	// What is my serverId
	serverId, err := strconv.Atoi(os.Args[1])
	if err != nil {
		log.Fatalf("Invalid serverId, must be an int %v", err)
	}
	fmt.Println("My server Id:", serverId)

	// Read server configs from file
	scs := readServerConfigs(os.Args[4])
	fmt.Println("Got the following server configs:", scs)

	/*
		Implement Distributed Sort
	*/
	var wg sync.WaitGroup
	go processRecords()
	nodesCount := len(scs.Servers)

	// step 1: begin listening
	serverAddress := net.JoinHostPort(scs.Servers[serverId].Host, scs.Servers[serverId].Port)
	listener := initListener(serverId, serverAddress, scs)
	defer listener.Close()
	wg.Add(nodesCount - 1)
	go acceptConnections(listener, &wg, nodesCount-1)

	// step 2: dial other servers
	conns := connectToAllServers(scs, serverId)
	defer connsClose(conns)

	// step 3: send records to other servers
	inputFile := openInputFile(os.Args[2])
	defer inputFile.Close()
	sendRecords(inputFile, conns, serverId, nodesCount)

	wg.Wait()
	close(recordsChan)
	<-recordsDone

	// step 4: sort records received from other servers
	sortRecordsAndSave(os.Args[3])
	log.Printf("Sorted %s to %s\n", os.Args[2], os.Args[3])
}
