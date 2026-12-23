







func fetchAll(urls []string) string {
    ch := make(chan string)
    for _, u := range urls {
        go func() { ch <- fetch(u) 
			}()
    }
    return <-ch
}





// type MyErr struct{}
// func (e *MyErr) Error() string { return "boom" }
 
// func do() error {
//     var e *MyErr = nil
//     return e
// }
 
// func main() {
//     if err := do(); err != nil {
//         fmt.Println("error!")
//     }
// }